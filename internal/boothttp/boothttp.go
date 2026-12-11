// Package boothttp is the unauthenticated HTTP server iPXE and UEFI HTTP
// boot load from. It serves only boot files, never the admin API.
package boothttp

import (
	"bytes"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/eliasthecactus/easypxe/internal/assets"
	"github.com/eliasthecactus/easypxe/internal/clients"
	"github.com/eliasthecactus/easypxe/internal/events"
)

type Handler struct {
	Files fs.FS // embedded loaders and wimboot
	// Menu returns boot.ipxe for a request: the loader stub (menu=false)
	// or the menu for one PC, with a note for the log.
	Menu func(r *http.Request, ip string) (body, note string, menu bool)
	Hub  *events.Hub
	// Render serves generated files (install.cmd, answer files). ok=false: not ours.
	Render func(p string, r *http.Request) (body, contentType string, ok bool)
	// Disk maps a path to a file of an imported image. ok=false: not ours.
	Disk func(p string) (file string, ok bool)
	// Clients, if set, follows boot clients for the dashboard.
	Clients *clients.Tracker
	// Label names a menu entry for the log ("" if unknown).
	Label func(entry string) string
	// Choice says what kind of entry a client chose.
	Choice func(entry string) clients.Choice

	mu      sync.Mutex
	reports map[string][]time.Time
	ranged  map[string]time.Time // ip+path of ranged reads already logged
}

func clientIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	switch {
	case p == "healthz": // container health check, not logged
		w.WriteHeader(http.StatusNoContent)
		return
	case p == "boot.ipxe":
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		body, note, full := h.Menu(r, ip)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodGet && full {
			mac := ""
			if m, err := net.ParseMAC(r.URL.Query().Get("mac")); err == nil {
				mac = m.String()
			}
			if note != "" {
				h.Hub.Info("http", mac, ip, "boot menu sent (%s)", clip(note, 120))
			} else {
				h.Hub.Info("http", mac, ip, "boot menu sent")
			}
			h.Clients.Seen(ip, clients.StageMenu, "")
		}
		http.ServeContent(w, r, "boot.ipxe", time.Time{}, strings.NewReader(body))
		return
	case p == "report":
		h.report(w, r, ip)
		return
	case p == "hello":
		h.hello(w, r, ip)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h.Render != nil {
		if body, ctype, ok := h.Render(p, r); ok {
			w.Header().Set("Content-Type", ctype)
			w.Header().Set("Cache-Control", "no-store")
			if r.Method == http.MethodGet {
				h.Hub.Info("http", "", ip, "sent /%s", p)
				if installerFiles[path.Base(p)] {
					h.Clients.Seen(ip, clients.StageInstalling, path.Base(p))
				}
			}
			http.ServeContent(w, r, path.Base(p), time.Time{}, strings.NewReader(body))
			return
		}
	}
	if strings.HasPrefix(p, "img/") || strings.HasPrefix(p, "iso/") {
		h.serveDisk(w, r, p, ip)
		return
	}
	f, err := h.Files.Open(p)
	if err != nil || p == "" || p == "VERSIONS" || strings.HasPrefix(path.Base(p), ".") {
		if !assets.Optional(p) {
			h.Hub.Warn("http", "", ip, "GET /%s: not found", p)
		}
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}
	rs, ok := f.(io.ReadSeeker)
	if !ok {
		b, err := io.ReadAll(f)
		if err != nil {
			http.Error(w, "read error", http.StatusInternalServerError)
			return
		}
		rs = bytes.NewReader(b)
	}
	if r.Method == http.MethodGet && r.Header.Get("Range") == "" {
		h.Hub.Info("http", "", ip, "sent /%s (%d KB)", p, st.Size()/1024)
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, path.Base(p), time.Time{}, rs)
}

// bootFiles are logged; other image files (thousands of packages) are not.
var bootFiles = map[string]bool{"boot.wim": true, "bcd": true, "boot.sdi": true, "vmlinuz": true,
	"initrd": true, "initrd.img": true, "initrd.gz": true, "linux": true, "filesystem.squashfs": true,
	"bootx64.efi": true, "bootnetx64.efi": true} // the last two: Secure Boot shims

// firstRanged reports whether ip has not read p with ranges in the last 10 minutes
// (sanboot reads an ISO in thousands of range requests; log it once).
func (h *Handler) firstRanged(ip, p string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ranged == nil {
		h.ranged = map[string]time.Time{}
	}
	now, k := time.Now(), ip+" "+p
	for key, t := range h.ranged {
		if now.Sub(t) > 10*time.Minute {
			delete(h.ranged, key)
		}
	}
	last, seen := h.ranged[k]
	h.ranged[k] = now
	return !seen || now.Sub(last) > 10*time.Minute
}

func (h *Handler) serveDisk(w http.ResponseWriter, r *http.Request, p, ip string) {
	file, ok := "", false
	if h.Disk != nil {
		file, ok = h.Disk(p)
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(file)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	if r.Method == http.MethodGet && (strings.HasPrefix(p, "iso/") || bootFiles[strings.ToLower(path.Base(p))]) {
		h.Clients.Seen(ip, clients.StageBooting, path.Base(p))
		if r.Header.Get("Range") == "" {
			h.Hub.Info("http", "", ip, "sent /%s (%d MB)", p, st.Size()>>20)
		} else if h.firstRanged(ip, p) {
			h.Hub.Info("http", "", ip, "reading /%s (%d MB)", p, st.Size()>>20)
		}
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, path.Base(p), st.ModTime(), f)
}

// report takes "install finished" callbacks from installed systems.
func (h *Handler) report(w http.ResponseWriter, r *http.Request, ip string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	h.mu.Lock()
	if h.reports == nil {
		h.reports = map[string][]time.Time{}
	}
	now := time.Now()
	recent := h.reports[ip][:0]
	for _, t := range h.reports[ip] {
		if now.Sub(t) < time.Minute {
			recent = append(recent, t)
		}
	}
	limited := len(recent) >= 10
	if !limited {
		recent = append(recent, now)
	}
	h.reports[ip] = recent
	h.mu.Unlock()
	if limited {
		http.Error(w, "too many reports", http.StatusTooManyRequests)
		return
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 512))
	q := r.URL.Query()
	msg := "install finished"
	if os := clip(q.Get("os"), 40); os != "" {
		msg += ": " + os
	}
	if name := clip(strings.TrimSpace(string(body)), 80); name != "" {
		msg += " (" + name + ")"
	}
	h.Hub.Info("report", "", ip, "%s", msg)
	h.Clients.Finished(ip, clip(strings.TrimSpace(string(body)), 80))
	w.WriteHeader(http.StatusNoContent)
}

// installerFiles are fetched by a starting installer (or, for Windows, by
// iPXE right before Setup starts with them).
var installerFiles = map[string]bool{"unattend.xml": true, "user-data": true, "preseed.cfg": true, "ks.cfg": true}

var entryRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

// hello is called by the boot menu after a choice: it links the client's
// MAC to its IP and records the entry.
func (h *Handler) hello(w http.ResponseWriter, r *http.Request, ip string) {
	q := r.URL.Query()
	mac, err := net.ParseMAC(q.Get("mac"))
	entry := strings.TrimPrefix(q.Get("entry"), "e-")
	if err != nil || !entryRe.MatchString(entry) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	label := entry
	if h.Label != nil {
		if l := h.Label(entry); l != "" {
			label = l
		}
	}
	h.Hub.Info("http", mac.String(), ip, "chose %q", clip(label, 80))
	kind := clients.ChoseOther
	if h.Choice != nil {
		kind = h.Choice(entry)
	}
	h.Clients.Chose(mac.String(), ip, entry, kind)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, "ok\n")
}

func clip(s string, n int) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, s)
	if len(s) > n {
		s = s[:n]
	}
	return s
}
