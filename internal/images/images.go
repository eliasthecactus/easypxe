// Package images imports installation media: Windows and Linux ISOs (by
// upload, URL or the import folder) and Debian netboot files. Windows and
// RHEL-family ISOs are extracted, Ubuntu and other ISOs are kept as files.
package images

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/eliasthecactus/easypxe/internal/events"
	"github.com/eliasthecactus/easypxe/internal/fsutil"
	"github.com/eliasthecactus/easypxe/internal/store"
)

const (
	KindWindows = "windows"
	KindUbuntu  = "ubuntu"
	KindRHEL    = "rhel"
	KindDebian  = "debian" // Debian netboot files
	KindLive    = "live"   // live-boot systems (GParted, Clonezilla, Debian Live)
	KindISO     = "iso"    // any other ISO, booted with sanboot

	StatusImporting = "importing"
	StatusReady     = "ready"
	StatusError     = "error"
)

type Image struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Kind     string    `json:"kind"`
	Status   string    `json:"status"`
	Error    string    `json:"error,omitempty"`
	Source   string    `json:"source"`
	Arch     string    `json:"arch,omitempty"`
	Version  string    `json:"version,omitempty"`
	Editions []Edition `json:"editions,omitempty"`
	Kernel   string    `json:"kernel,omitempty"` // live: kernel and initrd inside the image dir
	Initrd   string    `json:"initrd,omitempty"`
	Shim     string    `json:"shim,omitempty"`    // Linux: the distribution's signed shim (Secure Boot)
	ShimGen  int       `json:"shimGen,omitempty"` // its SBAT generation (below MinShimGen: revoked)
	Note     string    `json:"note,omitempty"`
	Size     int64     `json:"size"`
	Created  time.Time `json:"created"`
	Phase    string    `json:"phase,omitempty"`    // while importing
	Progress float64   `json:"progress,omitempty"` // 0..100 while importing

	autoName string
}

// DefaultLanguage of a Windows edition (by index), "" if unknown.
func (i Image) DefaultLanguage(index int) string {
	for _, e := range i.Editions {
		if e.Index == index {
			if e.Default != "" {
				return e.Default
			}
			if len(e.Languages) > 0 {
				return e.Languages[0]
			}
		}
	}
	return ""
}

func (i Image) Edition(index int) (Edition, bool) {
	for _, e := range i.Editions {
		if e.Index == index {
			return e, true
		}
	}
	return Edition{}, false
}

type job struct {
	id      string
	src     string // local file to import
	owned   bool   // src may be moved/deleted (upload, download, import folder)
	url     string
	release string // Debian netboot
}

type Manager struct {
	dir, uploads, importDir string
	st                      *store.Store
	hub                     *events.Hub
	sz                      string

	mu      sync.Mutex
	list    []Image
	cancels map[string]context.CancelFunc
	queue   chan job
	client  *http.Client
}

const storeKey = "images"

// ValidationError is returned for bad input, with the field it concerns.
type ValidationError struct{ Field, Msg string }

func (e *ValidationError) Error() string { return e.Msg }

func verr(field, format string, args ...any) error {
	return &ValidationError{Field: field, Msg: fmt.Sprintf(format, args...)}
}

func New(dataDir string, st *store.Store, hub *events.Hub) (*Manager, error) {
	m := &Manager{
		dir:       filepath.Join(dataDir, "images"),
		uploads:   filepath.Join(dataDir, "uploads"),
		importDir: filepath.Join(dataDir, "import"),
		st:        st, hub: hub, sz: find7z(),
		cancels: map[string]context.CancelFunc{},
		queue:   make(chan job, 64),
		client:  &http.Client{Timeout: 0},
	}
	for d, mode := range map[string]os.FileMode{m.dir: 0o755, m.uploads: 0o700, m.importDir: 0o755} {
		if err := os.MkdirAll(d, mode); err != nil {
			return nil, err
		}
		_ = os.Chmod(d, mode)
	}
	if _, err := st.GetJSON(storeKey, &m.list); err != nil {
		return nil, fmt.Errorf("load images: %w", err)
	}
	for i := range m.list {
		if m.list[i].Status == StatusImporting {
			m.list[i].Status, m.list[i].Error = StatusError, "import interrupted by a restart"
			m.list[i].Phase, m.list[i].Progress = "", 0
		}
	}
	ents, _ := os.ReadDir(m.dir)
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".tmp-") {
			os.RemoveAll(filepath.Join(m.dir, e.Name()))
		}
	}
	m.cleanUploads(24 * time.Hour)
	m.save()
	go m.worker()
	go m.addShims()
	return m, nil
}

func (m *Manager) Has7z() bool       { return m.sz != "" }
func (m *Manager) Dir() string       { return m.dir }
func (m *Manager) ImportDir() string { return m.importDir }

func (m *Manager) save() {
	if err := m.st.PutJSON(storeKey, m.list); err != nil {
		m.hub.Error("images", "", "", "save image list: %v", err)
	}
}

func (m *Manager) List() []Image {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Image, len(m.list))
	copy(out, m.list)
	return out
}

func (m *Manager) Get(id string) (Image, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, i := range m.list {
		if i.ID == id {
			return i, true
		}
	}
	return Image{}, false
}

func (m *Manager) update(id string, fn func(*Image)) {
	m.mu.Lock()
	for i := range m.list {
		if m.list[i].ID == id {
			fn(&m.list[i])
		}
	}
	m.mu.Unlock()
}

func (m *Manager) setProgress(id, phase string, pct float64) {
	m.update(id, func(i *Image) { i.Phase, i.Progress = phase, pct })
}

// File returns the on-disk path of rel inside a ready image.
func (m *Manager) File(id, rel string) (string, bool) {
	img, ok := m.Get(id)
	if !ok || img.Status != StatusReady {
		return "", false
	}
	return fsutil.Resolve(filepath.Join(m.dir, id), rel)
}

// ISO returns the kept ISO file of a ready image.
func (m *Manager) ISO(id string) (string, bool) { return m.File(id, "image.iso") }

func newID() string {
	b := make([]byte, 4)
	rand.Read(b)
	return hex.EncodeToString(b)
}

var nameRe = regexp.MustCompile(`^[^\x00-\x1f\x7f]{1,80}$`)

func cleanName(s string) string { return strings.TrimSpace(s) }

func (m *Manager) add(name, source string, j job) (Image, error) {
	name = cleanName(name)
	if name != "" && !nameRe.MatchString(name) {
		return Image{}, verr("name", "1 to 80 characters, one line")
	}
	img := Image{
		ID: newID(), Name: name, Status: StatusImporting, Source: source,
		Created: time.Now(), Phase: "queued",
	}
	j.id = img.ID
	m.mu.Lock()
	if len(m.queue) == cap(m.queue) {
		m.mu.Unlock()
		return Image{}, verr("", "too many imports queued")
	}
	m.list = append(m.list, img)
	m.save()
	m.mu.Unlock()
	m.queue <- j
	m.hub.Info("images", "", "", "import queued: %s", source)
	return img, nil
}

// ImportURL downloads an ISO over HTTP(S) and imports it.
func (m *Manager) ImportURL(raw, name string) (Image, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Image{}, verr("url", "must be an http:// or https:// URL")
	}
	return m.add(name, u.Redacted(), job{url: u.String()})
}

// ImportFolder imports a file from the import folder (it is moved or removed).
func (m *Manager) ImportFolder(file, name string) (Image, error) {
	if file == "" || file != filepath.Base(file) || strings.HasPrefix(file, ".") {
		return Image{}, verr("file", "invalid file name")
	}
	p := filepath.Join(m.importDir, file)
	if st, err := os.Stat(p); err != nil || !st.Mode().IsRegular() {
		return Image{}, verr("file", "file not found in the import folder")
	}
	m.mu.Lock()
	for _, i := range m.list {
		if i.Status == StatusImporting && i.Source == "import/"+file {
			m.mu.Unlock()
			return Image{}, verr("file", "this file is already being imported")
		}
	}
	m.mu.Unlock()
	return m.add(name, "import/"+file, job{src: p, owned: true})
}

// ImportUpload imports a finished upload.
func (m *Manager) ImportUpload(uploadID, name string) (Image, error) {
	u, err := m.upload(uploadID)
	if err != nil {
		return Image{}, err
	}
	if u.size != u.want {
		return Image{}, verr("upload", "upload is not complete (%d of %d bytes)", u.size, u.want)
	}
	final := filepath.Join(m.uploads, uploadID+".iso")
	if err := os.Rename(u.path, final); err != nil {
		return Image{}, err
	}
	os.Remove(u.meta)
	return m.add(name, u.name, job{src: final, owned: true})
}

var debianReleases = map[string]string{"trixie": "13", "bookworm": "12"}

// AddDebian downloads the official Debian netboot kernel and initrd.
func (m *Manager) AddDebian(release, name string) (Image, error) {
	ver, ok := debianReleases[release]
	if !ok {
		return Image{}, verr("release", "unknown Debian release")
	}
	if name == "" {
		name = fmt.Sprintf("Debian %s (%s) netboot", ver, release)
	}
	return m.add(name, "deb.debian.org "+release, job{release: release})
}

// Rename changes the display name.
func (m *Manager) Rename(id, name string) error {
	name = cleanName(name)
	if !nameRe.MatchString(name) {
		return verr("name", "1 to 80 characters, one line")
	}
	found := false
	m.update(id, func(i *Image) { i.Name, found = name, true })
	if !found {
		return os.ErrNotExist
	}
	m.mu.Lock()
	m.save()
	m.mu.Unlock()
	return nil
}

// Delete cancels an import or removes an image and its files.
func (m *Manager) Delete(id string) error {
	m.mu.Lock()
	idx := -1
	for i := range m.list {
		if m.list[i].ID == id {
			idx = i
		}
	}
	if idx < 0 {
		m.mu.Unlock()
		return os.ErrNotExist
	}
	img := m.list[idx]
	if c := m.cancels[id]; c != nil {
		c()
	}
	m.list = append(m.list[:idx], m.list[idx+1:]...)
	m.save()
	m.mu.Unlock()
	go func() {
		// wait for a running import to notice the cancel before removing files
		for i := 0; i < 50; i++ {
			m.mu.Lock()
			_, running := m.cancels[id]
			m.mu.Unlock()
			if !running {
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
		os.RemoveAll(filepath.Join(m.dir, id))
		os.RemoveAll(filepath.Join(m.dir, ".tmp-"+id))
	}()
	m.hub.Info("images", "", "", "image deleted: %s", firstNonEmpty(img.Name, img.Source))
	return nil
}

// FolderFile is a file waiting in the import folder.
type FolderFile struct {
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

func (m *Manager) FolderFiles() []FolderFile {
	out := []FolderFile{}
	ents, err := os.ReadDir(m.importDir)
	if err != nil {
		return out
	}
	for _, e := range ents {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if fi, err := e.Info(); err == nil && fi.Mode().IsRegular() {
			out = append(out, FolderFile{Name: e.Name(), Size: fi.Size(), Modified: fi.ModTime()})
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Name < out[b].Name })
	return out
}

func (m *Manager) worker() {
	for j := range m.queue {
		ctx, cancel := context.WithCancel(context.Background())
		m.mu.Lock()
		exists := false
		for _, i := range m.list {
			if i.ID == j.id {
				exists = true
			}
		}
		if exists {
			m.cancels[j.id] = cancel
		}
		m.mu.Unlock()
		if !exists { // deleted while queued
			cancel()
			if j.owned && j.src != "" && strings.HasPrefix(j.src, m.uploads) {
				os.Remove(j.src)
			}
			continue
		}
		err := m.process(ctx, j)
		cancel()
		m.mu.Lock()
		delete(m.cancels, j.id)
		m.mu.Unlock()
		img, still := m.Get(j.id)
		if !still {
			continue
		}
		if err != nil {
			msg := err.Error()
			if errors.Is(err, context.Canceled) {
				msg = "cancelled"
			}
			m.update(j.id, func(i *Image) { i.Status, i.Error, i.Phase, i.Progress = StatusError, msg, "", 0 })
			os.RemoveAll(filepath.Join(m.dir, ".tmp-"+j.id))
			m.hub.Error("images", "", "", "import of %s failed: %s", img.Source, msg)
		} else {
			size := fsutil.DirSize(filepath.Join(m.dir, j.id))
			m.update(j.id, func(i *Image) {
				i.Status, i.Phase, i.Progress, i.Size = StatusReady, "", 0, size
			})
			img, _ = m.Get(j.id)
			m.hub.Info("images", "", "", "image ready: %s (%s)", img.Name, img.Kind)
		}
		m.mu.Lock()
		m.save()
		m.mu.Unlock()
	}
}

func (m *Manager) process(ctx context.Context, j job) error {
	tmp := filepath.Join(m.dir, ".tmp-"+j.id)
	final := filepath.Join(m.dir, j.id)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	if j.release != "" {
		if err := m.fetchDebian(ctx, j.id, j.release, tmp); err != nil {
			return err
		}
		shim := findShim(tmp)
		gen := 0
		if shim != "" {
			gen = shimGeneration(filepath.Join(tmp, shim))
		}
		m.update(j.id, func(i *Image) {
			i.Kind, i.Arch, i.Version, i.Shim, i.ShimGen = KindDebian, "x64", debianReleases[j.release], shim, gen
		})
		return os.Rename(tmp, final)
	}
	src := j.src
	if j.url != "" {
		dl := filepath.Join(m.uploads, j.id+"-download.iso")
		defer os.Remove(dl)
		if err := m.download(ctx, j.id, j.url, dl); err != nil {
			return err
		}
		src = dl
	}
	if m.sz == "" {
		return errors.New("7-Zip (7z or 7zz) is not installed")
	}
	m.setProgress(j.id, "analyze", 0)
	paths, err := list(ctx, m.sz, src, "")
	if err != nil {
		return err
	}
	d := detect(paths)
	typ := ""
	if d.kind == KindISO { // maybe a UDF image opened in its ISO9660 view
		if p2, err := list(ctx, m.sz, src, "udf"); err == nil {
			if d2 := detect(p2); d2.kind != KindISO {
				paths, d, typ = p2, d2, "udf"
			}
		}
	}
	if d.extract != nil { // use the real spelling; skip files that are missing
		real := map[string]string{}
		for _, p := range paths {
			real[strings.ToLower(strings.TrimPrefix(p, "./"))] = p
		}
		var files []string
		for _, f := range d.extract {
			if p, ok := real[f]; ok {
				files = append(files, p)
			}
		}
		d.extract = files
	}
	st, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !d.keepISO || d.extract != nil {
		free, err := fsutil.FreeBytes(m.dir)
		if err == nil && !d.keepISO && free < uint64(float64(st.Size())*1.05) {
			return fmt.Errorf("not enough disk space to extract (%d MB free, about %d MB needed)", free>>20, st.Size()>>20)
		}
		m.setProgress(j.id, "extract", 0)
		if err := extract(ctx, m.sz, src, typ, tmp, d.extract, func(p float64) { m.setProgress(j.id, "extract", p) }); err != nil {
			return err
		}
	}
	img := Image{Kind: d.kind, Note: d.note, Kernel: d.kernel, Initrd: d.initrd}
	if linuxKind(d.kind) {
		if img.Shim = findShim(tmp); img.Shim != "" {
			img.ShimGen = shimGeneration(filepath.Join(tmp, img.Shim))
		}
	}
	if err := describe(&img, tmp); err != nil {
		return err
	}
	m.setProgress(j.id, "finish", 100)
	if d.keepISO {
		if img.Arch == "" {
			img.Arch = "x64"
		}
		dst := filepath.Join(tmp, "image.iso")
		if j.owned {
			if err := moveFile(src, dst); err != nil {
				return err
			}
		} else if err := copyFile(src, dst); err != nil {
			return err
		}
	} else if j.owned {
		os.Remove(src)
	}
	if err := os.Rename(tmp, final); err != nil {
		return err
	}
	base := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	m.update(j.id, func(i *Image) {
		i.Kind, i.Arch, i.Version, i.Editions = img.Kind, img.Arch, img.Version, img.Editions
		i.Kernel, i.Initrd, i.Shim, i.ShimGen = img.Kernel, img.Initrd, img.Shim, img.ShimGen
		i.Note = firstNonEmpty(d.note, img.Note)
		if i.Name == "" {
			i.Name = firstNonEmpty(img.autoName, strings.TrimSuffix(filepath.Base(i.Source), filepath.Ext(i.Source)), base)
		}
	})
	return nil
}

type progressWriter struct {
	n, total int64
	last     time.Time
	fn       func(float64)
}

func (p *progressWriter) Write(b []byte) (int, error) {
	p.n += int64(len(b))
	if time.Since(p.last) > 500*time.Millisecond {
		p.last = time.Now()
		if p.total > 0 {
			p.fn(float64(p.n) * 100 / float64(p.total))
		}
	}
	return len(b), nil
}

func (m *Manager) download(ctx context.Context, id, u, dst string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "easypxe")
	resp, err := m.client.Do(req)
	if err != nil {
		return fmt.Errorf("download: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download: %s", resp.Status)
	}
	if resp.ContentLength > 0 {
		if free, err := fsutil.FreeBytes(m.uploads); err == nil && uint64(resp.ContentLength) > free {
			return fmt.Errorf("not enough disk space for the download (%d MB free, %d MB needed)", free>>20, resp.ContentLength>>20)
		}
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	pw := &progressWriter{total: resp.ContentLength, fn: func(p float64) { m.setProgress(id, "download", p) }}
	m.setProgress(id, "download", 0)
	_, err = io.Copy(io.MultiWriter(f, pw), resp.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("download: %w", err)
	}
	return nil
}

func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := copyFile(src, dst); err != nil {
		return err
	}
	return os.Remove(src)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func resolveIn(dir, rel string) (string, bool) { return fsutil.Resolve(dir, rel) }
