package app

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/eliasthecactus/easypxe/internal/assets"
	"github.com/eliasthecactus/easypxe/internal/auth"
	"github.com/eliasthecactus/easypxe/internal/images"
	"github.com/eliasthecactus/easypxe/internal/menu"
	"github.com/eliasthecactus/easypxe/internal/netinfo"
	"github.com/eliasthecactus/easypxe/internal/profiles"
	"github.com/eliasthecactus/easypxe/internal/settings"
	"github.com/eliasthecactus/easypxe/web"
)

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	if v, ok := settings.IsValidation(err); ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": v.Msg, "field": v.Field})
		return
	}
	var iv *images.ValidationError
	if errors.As(err, &iv) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": iv.Msg, "field": iv.Field})
		return
	}
	var pv *profiles.ValidationError
	if errors.As(err, &pv) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": pv.Msg, "field": pv.Field})
		return
	}
	if errors.Is(err, os.ErrNotExist) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
}

func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return &settings.ValidationError{Field: "", Msg: "invalid JSON: " + err.Error()}
	}
	return nil
}

func remoteIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

// securityHeaders applies to everything the UI server sends.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	api := http.NewServeMux()

	mux.HandleFunc("POST /api/login", a.handleLogin)
	mux.HandleFunc("POST /api/logout", a.handleLogout)
	mux.HandleFunc("GET /api/session", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"authenticated": a.auth.Valid(auth.Token(r)), "user": a.cfg.AdminUser, "version": a.version})
	})

	api.HandleFunc("GET /api/status", a.handleStatus)
	api.HandleFunc("GET /api/interfaces", func(w http.ResponseWriter, r *http.Request) {
		ifs, err := netinfo.List()
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, ifs)
	})
	api.HandleFunc("GET /api/settings", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, a.settings.Get())
	})
	api.HandleFunc("PUT /api/settings/network", func(w http.ResponseWriter, r *http.Request) {
		var n settings.Network
		if err := readJSON(r, &n); err != nil {
			writeError(w, err)
			return
		}
		if n.Full.DNS == nil {
			n.Full.DNS = []string{}
		}
		if err := a.settings.SetNetwork(n); err != nil {
			writeError(w, err)
			return
		}
		a.hub.Info("system", "", remoteIP(r), "network settings changed (mode %s)", n.Mode)
		writeJSON(w, http.StatusOK, a.settings.Get())
	})
	api.HandleFunc("PUT /api/settings/menu", func(w http.ResponseWriter, r *http.Request) {
		var raw map[string]json.RawMessage
		if err := readJSON(r, &raw); err != nil {
			writeError(w, err)
			return
		}
		b, _ := json.Marshal(raw)
		var m settings.Menu
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&m); err != nil {
			writeError(w, &settings.ValidationError{Msg: "invalid JSON: " + err.Error()})
			return
		}
		// API clients from before v0.3 know neither rules nor
		// localAfterInstall: those keep their value.
		cur := a.settings.Get().Menu
		if _, ok := raw["rules"]; !ok {
			m.Rules = cur.Rules
		}
		if _, ok := raw["localAfterInstall"]; !ok {
			m.LocalAfterInstall = cur.LocalAfterInstall // not the "on" UnmarshalJSON assumes
		}
		if err := a.settings.SetMenu(m); err != nil {
			writeError(w, err)
			return
		}
		a.hub.Info("system", "", remoteIP(r), "boot menu changed (%d entries)", len(m.Entries))
		writeJSON(w, http.StatusOK, a.settings.Get())
	})
	api.HandleFunc("POST /api/menu/preview", func(w http.ResponseWriter, r *http.Request) {
		var m settings.Menu
		if err := readJSON(r, &m); err != nil {
			writeError(w, err)
			return
		}
		if err := m.Validate(); err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"script": menu.Render(m, a.bootURL(), lookup{a}, menu.Decision{})})
	})
	api.HandleFunc("GET /api/dhcp/values", func(w http.ResponseWriter, r *http.Request) {
		c, err := a.dhcpConfig(a.settings.Get())
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, c.BootValues())
	})
	api.HandleFunc("GET /api/leases", func(w http.ResponseWriter, r *http.Request) {
		ls, err := a.st.Leases()
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, ls)
	})
	api.HandleFunc("DELETE /api/leases/{mac}", func(w http.ResponseWriter, r *http.Request) {
		if err := a.st.DeleteLease(r.PathValue("mac")); err != nil {
			writeError(w, err)
			return
		}
		a.mu.Lock()
		a.lastNet = "" // force a reload of the pool
		a.mu.Unlock()
		a.applyNetwork(a.settings.Get())
		w.WriteHeader(http.StatusNoContent)
	})
	api.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		evs, err := a.st.Events(limit, r.URL.Query().Get("kind"))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, evs)
	})
	api.HandleFunc("GET /api/events/stream", a.handleStream)
	api.HandleFunc("GET /api/clients", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, a.clientList())
	})
	api.HandleFunc("GET /api/installs", a.handleInstalls)
	api.HandleFunc("GET /api/backup", a.handleBackupExport)
	api.HandleFunc("POST /api/update/check", func(w http.ResponseWriter, r *http.Request) {
		if !a.updates.Status().Enabled {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "the update check is off (EASYPXE_UPDATE_CHECK=off or a development build)"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		a.updates.Check(ctx)
		writeJSON(w, http.StatusOK, a.updates.Status())
	})
	api.HandleFunc("POST /api/backup/import", a.handleBackupImport)
	a.routesRules(api)
	api.HandleFunc("POST /api/network/scan", func(w http.ResponseWriter, r *http.Request) {
		res := a.runScan()
		writeJSON(w, http.StatusOK, map[string]any{"scan": res, "checks": a.checks()})
	})
	a.imageRoutes(api)

	mux.Handle("/api/", a.auth.Require(api))
	mux.Handle("/", uiHandler())
	return securityHeaders(mux)
}

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !auth.CSRFOK(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "missing " + auth.CSRFHeader + " header"})
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, err)
		return
	}
	ip := remoteIP(r)
	tok, err := a.auth.Login(body.Username, body.Password, ip)
	switch {
	case errors.Is(err, auth.ErrRateLimited):
		a.hub.Warn("system", "", ip, "login blocked: too many failed attempts")
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": err.Error()})
		return
	case err != nil:
		a.hub.Warn("system", "", ip, "failed login for %q", clipName(body.Username))
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": auth.ErrInvalid.Error()})
		return
	}
	a.auth.SetCookie(w, tok)
	a.hub.Info("system", "", ip, "admin logged in")
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true, "user": a.cfg.AdminUser})
}

func clipName(s string) string {
	if len(s) > 40 {
		s = s[:40]
	}
	return strings.Map(func(r rune) rune {
		if r < 32 {
			return -1
		}
		return r
	}, s)
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	if !auth.CSRFOK(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "missing " + auth.CSRFHeader + " header"})
		return
	}
	a.auth.Logout(auth.Token(r))
	a.auth.ClearCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

type serviceStatus struct {
	Running bool   `json:"running"`
	Port    int    `json:"port"`
	Error   string `json:"error,omitempty"`
}

func (a *App) handleStatus(w http.ResponseWriter, r *http.Request) {
	s := a.settings.Get()
	a.mu.Lock()
	resolved, netErr, bootErr, scan := a.net, a.netErr, a.bootHTTPErr, a.scan
	a.mu.Unlock()
	host, _ := os.Hostname()
	ip, subnet := "", ""
	if resolved.IP != nil {
		ip = resolved.IP.String()
	}
	if resolved.Net != nil {
		subnet = resolved.Net.String()
	}
	leases, _ := a.st.Leases()
	active := 0
	for _, l := range leases {
		if l.Expires.After(time.Now()) {
			active++
		}
	}
	tf := a.tftp.Status()
	writeJSON(w, http.StatusOK, map[string]any{
		"version":   a.version,
		"uptimeSec": int(time.Since(a.started).Seconds()),
		"hostname":  host,
		"network": map[string]any{
			"iface": resolved.Iface, "serverIp": ip, "subnet": subnet, "error": netErr,
			"mode": s.Network.Mode, "bootUrl": a.bootURL(), "secureBoot": s.Network.SecureBoot,
		},
		"services": map[string]any{
			"dhcp": a.dhcp.Status(),
			"tftp": serviceStatus{Running: tf.Running, Port: tf.Port, Error: tf.Error},
			"http": serviceStatus{Running: bootErr == "", Port: a.cfg.BootPort, Error: bootErr},
			"ui":   map[string]any{"port": a.cfg.UIPort, "tls": a.cfg.TLS},
			"smb":  a.smb.Status(),
		},
		"disk":         a.diskStatus(),
		"images":       len(a.images.List()),
		"assets":       map[string]any{"versions": assets.Versions(), "missing": assets.Missing()},
		"activeLeases": active,
		"checks":       a.checks(),
		"scan":         scan,
		"update":       a.updates.Status(),
	})
}

// handleStream pushes new events as server-sent events.
func (a *App) handleStream(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	ch, stop := a.hub.Subscribe()
	defer stop()
	fmt.Fprint(w, ": connected\n\n")
	fl.Flush()
	tick := time.NewTicker(25 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			if !a.auth.Valid(auth.Token(r)) {
				return
			}
			fmt.Fprint(w, ": ping\n\n")
			fl.Flush()
		case e := <-ch:
			b, _ := json.Marshal(e)
			fmt.Fprintf(w, "data: %s\n\n", b)
			fl.Flush()
		}
	}
}

// uiHandler serves the embedded single-page app, falling back to index.html.
func uiHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if st, err := fs.Stat(web.Dist, p); p == "" || err != nil || st.IsDir() {
			p = "index.html"
		}
		b, err := fs.ReadFile(web.Dist, p)
		if err != nil {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprintln(w, "The web UI was not built into this binary. Run: cd web && npm ci && npm run build, then rebuild.")
			return
		}
		if p == "index.html" {
			w.Header().Set("Cache-Control", "no-cache")
		} else if strings.HasPrefix(p, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		http.ServeContent(w, r, path.Base(p), time.Time{}, bytes.NewReader(b))
	})
}

// handleInstalls lists the install history, as JSON or (format=csv) as a
// CSV file for a spreadsheet.
func (a *App) handleInstalls(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	list, err := a.st.Installs(limit)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if r.URL.Query().Get("format") != "csv" {
		writeJSON(w, http.StatusOK, list)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="easypxe-installs.csv"`)
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"time", "host", "mac", "ip", "entry", "firmware"})
	for _, in := range list {
		_ = cw.Write([]string{in.Time.Format(time.RFC3339), csvSafe(in.Host), in.MAC, in.IP, csvSafe(in.Entry), in.Firmware})
	}
	cw.Flush()
}

// csvSafe keeps spreadsheet programs from running a value as a formula
// (host names come from the installed systems).
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
