// Package app wires the services together and runs easypxe.
package app

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/eliasthecactus/easypxe/internal/assets"
	"github.com/eliasthecactus/easypxe/internal/auth"
	"github.com/eliasthecactus/easypxe/internal/boothttp"
	"github.com/eliasthecactus/easypxe/internal/clients"
	"github.com/eliasthecactus/easypxe/internal/config"
	"github.com/eliasthecactus/easypxe/internal/dhcp"
	"github.com/eliasthecactus/easypxe/internal/events"
	"github.com/eliasthecactus/easypxe/internal/images"
	"github.com/eliasthecactus/easypxe/internal/netinfo"
	"github.com/eliasthecactus/easypxe/internal/portcheck"
	"github.com/eliasthecactus/easypxe/internal/profiles"
	"github.com/eliasthecactus/easypxe/internal/settings"
	"github.com/eliasthecactus/easypxe/internal/smb"
	"github.com/eliasthecactus/easypxe/internal/store"
	"github.com/eliasthecactus/easypxe/internal/tftpd"
	"github.com/eliasthecactus/easypxe/internal/tlsutil"
	"github.com/eliasthecactus/easypxe/internal/update"
)

type App struct {
	cfg      *config.Config
	version  string
	started  time.Time
	st       *store.Store
	hub      *events.Hub
	settings *settings.Manager
	dhcp     *dhcp.Service
	tftp     *tftpd.Server
	auth     *auth.Auth
	images   *images.Manager
	profiles *profiles.Manager
	smb      *smb.Server
	clients  *clients.Tracker

	scanMu      sync.Mutex // one network scan at a time
	mu          sync.Mutex
	scan        *dhcp.ScanResult
	lastScanLog string
	// netWaitLogged is the network error last logged while waiting for
	// the interface ("" when the network is fine)
	netWaitLogged string

	updates *update.Checker

	saveMu       sync.Mutex
	savedClients uint64 // tracker version last saved
	lastNet      string // JSON of the last applied network settings
	net          netinfo.Resolved
	netErr       string
	bootHTTPErr  string
	uiErr        string
}

func New(cfg *config.Config, version string) (*App, error) {
	// The data dir must be traversable for the SMB share user (images/),
	// everything else in it stays private.
	if err := os.MkdirAll(cfg.DataDir, 0o711); err != nil {
		return nil, fmt.Errorf("data dir: %w", err)
	}
	if st, err := os.Stat(cfg.DataDir); err == nil && st.Mode().Perm()&0o001 == 0 {
		_ = os.Chmod(cfg.DataDir, st.Mode().Perm()|0o711)
	}
	dbPath := filepath.Join(cfg.DataDir, "easypxe.db")
	st, err := store.Open(dbPath)
	if err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	for _, f := range []string{dbPath, dbPath + "-wal", dbPath + "-shm"} {
		_ = os.Chmod(f, 0o600)
	}
	hub := events.NewHub(st)
	sm, err := settings.Load(st, cfg.Interface, cfg.ServerIP)
	if err != nil {
		return nil, err
	}
	im, err := images.New(cfg.DataDir, st, hub)
	if err != nil {
		return nil, err
	}
	pm, err := profiles.Load(st)
	if err != nil {
		return nil, err
	}
	a := &App{
		cfg: cfg, version: version, started: time.Now(), st: st, hub: hub, settings: sm,
		dhcp: dhcp.New(hub, st), tftp: tftpd.New(assets.FS, hub),
		auth:   auth.New(cfg.AdminUser, cfg.AdminPassword, cfg.TLS),
		images: im, profiles: pm, smb: smb.New(cfg.DataDir, im.Dir(), st, hub),
		clients: clients.New(),
		updates: update.New(version, cfg.UpdateCheck),
	}
	var saved json.RawMessage
	if found, err := st.GetJSON(clientsKey, &saved); err == nil && found {
		if err := a.clients.Restore(saved); err != nil {
			log.Printf("boot clients: %v", err)
		}
	}
	a.clients.OnFinished = a.recordInstall
	a.dhcp.Clients = a.clients
	a.tftp.Clients = a.clients
	sm.Check = a.checkMenu
	return a, nil
}

// dhcpConfig resolves the network settings into what the DHCP service needs.
func (a *App) dhcpConfig(s settings.Settings) (dhcp.Config, error) {
	n := s.Network
	r, err := netinfo.Resolve(n.Interface, n.ServerIP)
	a.mu.Lock()
	a.net = r
	a.netErr = ""
	if err != nil {
		a.netErr = err.Error()
	}
	a.mu.Unlock()
	own := ""
	if ifc, e := net.InterfaceByName(r.Iface); e == nil && len(ifc.HardwareAddr) > 0 {
		own = ifc.HardwareAddr.String()
	}
	return dhcp.Config{
		Mode: n.Mode, Iface: r.Iface, ServerIP: r.IP, BootPort: a.cfg.BootPort,
		EFILoader: n.EFILoader, SecureBoot: n.SecureBoot, Full: n.Full, OwnMAC: own,
	}, err
}

func (a *App) applyNetwork(s settings.Settings) {
	key, _ := json.Marshal(s.Network)
	a.mu.Lock()
	same := a.lastNet == string(key)
	a.lastNet = string(key)
	a.mu.Unlock()
	if same {
		return
	}
	c, err := a.dhcpConfig(s)
	if err != nil {
		// At boot the interface may not have its address yet: try again
		// every 10 seconds while the settings stay the same.
		a.mu.Lock()
		first := a.netWaitLogged != err.Error()
		a.netWaitLogged = err.Error()
		a.mu.Unlock()
		if first {
			a.hub.Error("system", "", "", "network: %v (trying again every 10 seconds)", err)
		}
		a.dhcp.Stop()
		time.AfterFunc(10*time.Second, func() {
			a.mu.Lock()
			retry := a.lastNet == string(key)
			if retry {
				a.lastNet = ""
			}
			a.mu.Unlock()
			if retry {
				a.applyNetwork(a.settings.Get())
			}
		})
		return
	}
	a.mu.Lock()
	recovered := a.netWaitLogged != ""
	a.netWaitLogged = ""
	a.mu.Unlock()
	if recovered {
		a.hub.Info("system", "", "", "network: %s is ready (%s)", c.Iface, c.ServerIP)
	}
	if s.Network.Mode == settings.ModeFull && a.net.Net != nil {
		if start := net.ParseIP(s.Network.Full.RangeStart); start != nil && !a.net.Net.Contains(start) {
			a.hub.Warn("dhcp", "", "", "range %s is not in the subnet of %s (%s)", s.Network.Full.RangeStart, a.net.Iface, a.net.Net)
		}
	}
	_ = a.dhcp.Apply(c)
	go func() { // after a change, look again for other DHCP servers
		time.Sleep(2 * time.Second)
		a.runScan()
	}()
}

// bootURL is what clients use to reach the boot HTTP server.
func (a *App) bootURL() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	ip := "0.0.0.0"
	if a.net.IP != nil {
		ip = a.net.IP.String()
	}
	return fmt.Sprintf("http://%s:%d", ip, a.cfg.BootPort)
}

// Run starts everything and blocks until SIGINT/SIGTERM.
func (a *App) Run() error {
	defer a.st.Close()
	a.hub.Info("system", "", "", "easypxe %s starting", a.version)
	if m := assets.Missing(); len(m) > 0 {
		a.hub.Error("system", "", "", "boot files missing from this build: %v (run scripts/fetch-assets.sh)", m)
	}

	a.applyNetwork(a.settings.Get())
	a.settings.OnChange(a.applyNetwork)
	go func() {
		t := time.NewTicker(scanEvery)
		defer t.Stop()
		for range t.C {
			a.runScan()
		}
	}()
	go func() {
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		for range t.C {
			a.saveClients()
		}
	}()
	runCtx, stopRun := context.WithCancel(context.Background())
	defer stopRun()
	go a.updates.Run(runCtx)
	a.tftp.Start(a.cfg.TFTPPort)
	a.smb.Start()
	if !a.images.Has7z() {
		a.hub.Warn("images", "", "", "7-Zip (7z or 7zz) is not installed: ISO import is not possible")
	}

	boot := &http.Server{
		Addr: fmt.Sprintf(":%d", a.cfg.BootPort),
		Handler: &boothttp.Handler{Files: assets.FS, Menu: a.bootMenu, Hub: a.hub, Render: a.renderBoot, Disk: a.diskFile,
			Clients: a.clients, Label: a.entryLabel, Choice: a.entryChoice},
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		// A busy port is tried again every 15 seconds.
		logged := ""
		for {
			ln, err := net.Listen("tcp", boot.Addr)
			if err == nil {
				a.mu.Lock()
				a.bootHTTPErr = ""
				a.mu.Unlock()
				if logged != "" {
					a.hub.Info("http", "", "", "boot HTTP server running on TCP %d", a.cfg.BootPort)
				}
				err = boot.Serve(ln)
				if errors.Is(err, http.ErrServerClosed) {
					return
				}
			}
			msg := portcheck.Explain(err, "tcp", a.cfg.BootPort)
			a.mu.Lock()
			a.bootHTTPErr = msg
			a.mu.Unlock()
			if msg != logged {
				a.hub.Error("http", "", "", "boot HTTP server: %s", msg)
				logged = msg
			}
			time.Sleep(15 * time.Second)
		}
	}()

	ui := &http.Server{
		Addr:              fmt.Sprintf(":%d", a.cfg.UIPort),
		Handler:           a.routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	uiErr := make(chan error, 1)
	go func() {
		var err error
		if a.cfg.TLS {
			certFile, keyFile := a.cfg.TLSCert, a.cfg.TLSKey
			if certFile == "" {
				hosts := []string{}
				if h, e := os.Hostname(); e == nil {
					hosts = append(hosts, h)
				}
				if a.net.IP != nil {
					hosts = append(hosts, a.net.IP.String())
				}
				certFile, keyFile, err = tlsutil.EnsureSelfSigned(filepath.Join(a.cfg.DataDir, "tls"), hosts)
				if err != nil {
					uiErr <- fmt.Errorf("certificate: %w", err)
					return
				}
			}
			ui.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
			log.Printf("web UI on https://<server>:%d", a.cfg.UIPort)
			err = ui.ListenAndServeTLS(certFile, keyFile)
		} else {
			log.Printf("web UI on http://<server>:%d (TLS off)", a.cfg.UIPort)
			err = ui.ListenAndServe()
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			if portcheck.InUse(err) {
				err = errors.New(portcheck.Explain(err, "tcp", a.cfg.UIPort))
			}
			uiErr <- err
		}
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	select {
	case s := <-sig:
		a.hub.Info("system", "", "", "stopping (%s)", s)
	case err := <-uiErr:
		a.hub.Error("system", "", "", "web UI: %v", err)
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = ui.Shutdown(ctx)
	_ = boot.Shutdown(ctx)
	a.dhcp.Stop()
	a.tftp.Stop()
	a.smb.Stop()
	a.saveClients()
	return nil
}

// clientsKey stores the boot clients list, so it survives a restart.
const clientsKey = "clients"

// saveClients stores the boot clients list when it changed.
func (a *App) saveClients() {
	a.saveMu.Lock()
	defer a.saveMu.Unlock()
	if v := a.clients.Version(); v == a.savedClients {
		return
	}
	b, v := a.clients.Snapshot()
	if err := a.st.PutJSON(clientsKey, json.RawMessage(b)); err != nil {
		log.Printf("save boot clients: %v", err)
		return
	}
	a.savedClients = v
}

// recordInstall adds a finished install to the history.
func (a *App) recordInstall(c clients.Client) {
	in := store.Install{Time: time.Now(), MAC: c.MAC, IP: c.IP, Host: c.Host, Entry: a.entryLabel(c.Entry), Firmware: c.Firmware}
	if c.Installed != nil {
		in.Time = *c.Installed
	}
	if err := a.st.AddInstall(in); err != nil {
		a.hub.Error("system", c.MAC, c.IP, "install history: %v", err)
	}
	if c.MAC != "" {
		if err := a.st.SetInstalled(store.Installed{MAC: c.MAC, Time: in.Time, Host: c.Host, Entry: in.Entry}); err != nil {
			a.hub.Error("system", c.MAC, c.IP, "installed PCs: %v", err)
		}
	}
}
