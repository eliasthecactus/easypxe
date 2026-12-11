package images

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/eliasthecactus/easypxe/internal/fsutil"
)

// Uploads are written in chunks to data/uploads/<id>.part, so a broken
// upload can continue where it stopped.

type uploadMeta struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type upload struct {
	name, path, meta string
	size, want       int64
}

var uploadIDRe = regexp.MustCompile(`^[0-9a-f]{16}$`)

// MaxUpload is the largest ISO accepted (64 GB).
const MaxUpload = 64 << 30

// CreateUpload starts an upload of size bytes.
func (m *Manager) CreateUpload(name string, size int64) (string, error) {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	if !nameRe.MatchString(name) || name == "." || name == "/" {
		return "", verr("name", "invalid file name")
	}
	if size <= 0 || size > MaxUpload {
		return "", verr("size", "file size must be between 1 byte and 64 GB")
	}
	if free, err := fsutil.FreeBytes(m.uploads); err == nil && uint64(size) > free {
		return "", verr("size", "not enough disk space (%d MB free, %d MB needed)", free>>20, size>>20)
	}
	id := newID() + newID()
	b, _ := json.Marshal(uploadMeta{Name: name, Size: size})
	if err := os.WriteFile(filepath.Join(m.uploads, id+".json"), b, 0o640); err != nil {
		return "", err
	}
	f, err := os.Create(filepath.Join(m.uploads, id+".part"))
	if err != nil {
		return "", err
	}
	f.Close()
	return id, nil
}

func (m *Manager) upload(id string) (upload, error) {
	if !uploadIDRe.MatchString(id) {
		return upload{}, verr("upload", "invalid upload id")
	}
	u := upload{path: filepath.Join(m.uploads, id+".part"), meta: filepath.Join(m.uploads, id+".json")}
	b, err := os.ReadFile(u.meta)
	if err != nil {
		return upload{}, verr("upload", "upload not found")
	}
	var meta uploadMeta
	if err := json.Unmarshal(b, &meta); err != nil {
		return upload{}, err
	}
	st, err := os.Stat(u.path)
	if err != nil {
		return upload{}, verr("upload", "upload not found")
	}
	u.name, u.want, u.size = meta.Name, meta.Size, st.Size()
	return u, nil
}

// UploadSize returns how many bytes of an upload have arrived.
func (m *Manager) UploadSize(id string) (int64, int64, error) {
	u, err := m.upload(id)
	return u.size, u.want, err
}

// ErrOffset means the chunk does not continue the file; the caller should
// resume from the current size.
var ErrOffset = errors.New("offset does not match the uploaded size")

// AppendUpload writes a chunk that starts at offset.
func (m *Manager) AppendUpload(id string, offset int64, r io.Reader) (int64, error) {
	u, err := m.upload(id)
	if err != nil {
		return 0, err
	}
	if offset != u.size {
		return u.size, ErrOffset
	}
	f, err := os.OpenFile(u.path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return u.size, err
	}
	n, err := io.Copy(f, io.LimitReader(r, u.want-u.size+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	size := u.size + n
	if size > u.want {
		os.Truncate(u.path, u.want)
		return u.want, fmt.Errorf("more data than announced")
	}
	return size, err
}

// CancelUpload removes an unfinished upload.
func (m *Manager) CancelUpload(id string) error {
	u, err := m.upload(id)
	if err != nil {
		return err
	}
	os.Remove(u.path)
	os.Remove(u.meta)
	return nil
}

// cleanUploads removes uploads and downloads older than age.
func (m *Manager) cleanUploads(age time.Duration) {
	ents, _ := os.ReadDir(m.uploads)
	for _, e := range ents {
		if fi, err := e.Info(); err == nil && time.Since(fi.ModTime()) > age {
			os.Remove(filepath.Join(m.uploads, e.Name()))
		}
	}
}
