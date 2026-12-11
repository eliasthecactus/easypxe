package app

import (
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/eliasthecactus/easypxe/internal/clients"
	"github.com/eliasthecactus/easypxe/internal/dhcp"
	"github.com/eliasthecactus/easypxe/internal/fsutil"
	"github.com/eliasthecactus/easypxe/internal/settings"
)

// scanEvery is how often the network is scanned for other DHCP servers.
const scanEvery = 15 * time.Minute

// check is one line of the dashboard's "checks" panel. The UI translates
// Code with Params; Msg is the English text (also used in the log).
type check struct {
	Level  string            `json:"level"` // ok, warn, err
	Code   string            `json:"code"`
	Params map[string]string `json:"params,omitempty"`
	Msg    string            `json:"msg"`
}

// runScan looks for DHCP and boot servers on the serving interface.
func (a *App) runScan() dhcp.ScanResult {
	a.scanMu.Lock()
	defer a.scanMu.Unlock()
	a.mu.Lock()
	iface := a.net.Iface
	a.mu.Unlock()
	var res dhcp.ScanResult
	if iface == "" {
		res = dhcp.ScanResult{Time: time.Now(), Servers: []dhcp.Found{}, Error: "no network interface"}
	} else {
		var mac net.HardwareAddr
		if ifc, err := net.InterfaceByName(iface); err == nil {
			mac = ifc.HardwareAddr
		}
		res = dhcp.Scan(iface, mac, 6*time.Second)
	}
	a.mu.Lock()
	a.scan = &res
	a.mu.Unlock()
	a.logScan()
	return res
}

// logScan writes the scan result and its problems to the log when they change.
func (a *App) logScan() {
	a.mu.Lock()
	res, own := a.scan, a.net.IP
	a.mu.Unlock()
	if res == nil {
		return
	}
	var parts []string
	for _, f := range res.Others(own) {
		parts = append(parts, describeServer(f))
	}
	summary := "no other DHCP server answered"
	if res.Error != "" {
		summary = "failed: " + res.Error
	} else if len(parts) > 0 {
		summary = strings.Join(parts, "; ")
	}
	var problems []string
	for _, c := range a.checks() {
		if strings.HasPrefix(c.Code, "scan.") && c.Level != "ok" {
			problems = append(problems, c.Level+":"+c.Msg)
		}
	}
	key := summary + "|" + strings.Join(problems, "|")
	a.mu.Lock()
	same := key == a.lastScanLog
	a.lastScanLog = key
	a.mu.Unlock()
	if same {
		return
	}
	if res.Iface == "" {
		a.hub.Info("dhcp", "", "", "network scan: %s", summary)
	} else {
		a.hub.Info("dhcp", "", "", "network scan on %s: %s", res.Iface, summary)
	}
	for _, p := range problems {
		level, msg, _ := strings.Cut(p, ":")
		if level == "err" {
			a.hub.Error("dhcp", "", "", "%s", msg)
		} else {
			a.hub.Warn("dhcp", "", "", "%s", msg)
		}
	}
}

func describeServer(f dhcp.Found) string {
	var what []string
	if f.Address {
		what = append(what, "offers addresses")
	}
	if f.Boot {
		b := "answers boot clients"
		if f.BootFile != "" {
			b += " with " + f.BootFile
			if f.NextServer != "" {
				b += " from " + f.NextServer
			}
		}
		what = append(what, b)
	}
	return f.ID + " (" + strings.Join(what, ", ") + ")"
}

// pointsHere reports whether a boot answer sends clients to this server.
func pointsHere(f dhcp.Found, own net.IP) bool {
	if own == nil {
		return false
	}
	return f.NextServer == own.String() || strings.Contains(f.BootFile, "//"+own.String()+":") || strings.Contains(f.BootFile, "//"+own.String()+"/")
}

// checks lists what may stop clients from booting.
func (a *App) checks() []check {
	s := a.settings.Get()
	a.mu.Lock()
	res, r := a.scan, a.net
	a.mu.Unlock()
	out := []check{}
	add := func(level, code, msg string, kv ...string) {
		c := check{Level: level, Code: code, Msg: msg}
		if len(kv) > 0 {
			c.Params = map[string]string{}
			for i := 0; i+1 < len(kv); i += 2 {
				c.Params[kv[i]] = kv[i+1]
			}
		}
		out = append(out, c)
	}
	mode := s.Network.Mode
	if res != nil && res.Error != "" {
		add("warn", "scan.failed", "network scan failed: "+res.Error, "msg", res.Error)
	} else if res != nil {
		var dhcpSrv, bootSrv, bootIDs, hereSrv []string
		for _, f := range res.Others(r.IP) {
			if f.Address {
				dhcpSrv = append(dhcpSrv, f.ID)
			}
			if f.Boot {
				if pointsHere(f, r.IP) {
					hereSrv = append(hereSrv, f.ID)
				} else {
					bootSrv = append(bootSrv, describeServer(f))
					bootIDs = append(bootIDs, f.ID)
				}
			}
		}
		switch mode {
		case settings.ModeProxy:
			if len(dhcpSrv) == 0 {
				add("warn", "scan.noDhcp", "proxyDHCP mode, but no DHCP server answered: clients get no address. On a network without DHCP server use full DHCP mode.")
			}
		case settings.ModeFull:
			if len(dhcpSrv) > 0 {
				list := strings.Join(dhcpSrv, ", ")
				add("err", "scan.conflict", "full DHCP mode, but another DHCP server answers ("+list+"): two DHCP servers on one network hand out conflicting addresses. Use proxyDHCP mode or turn the other server off.", "servers", list)
			}
		case settings.ModeOff:
			switch {
			case len(hereSrv) > 0:
				add("ok", "scan.offOk", "the DHCP server "+strings.Join(hereSrv, ", ")+" sends boot clients to this server", "servers", strings.Join(hereSrv, ", "))
			case len(bootSrv) == 0:
				add("warn", "scan.offNone", "DHCP off, and no DHCP server sends boot clients anywhere: set options 66 and 67 on your DHCP server (see Network)")
			}
		}
		if len(bootSrv) > 0 {
			list := strings.Join(bootSrv, "; ")
			add("warn", "scan.otherBoot", "another server answers network boot clients: "+list+". Clients may boot from it instead.", "servers", strings.Join(bootIDs, ", "))
		}
	}
	if mode == settings.ModeFull && r.Net != nil {
		for _, ip := range []string{s.Network.Full.RangeStart, s.Network.Full.RangeEnd} {
			if p := net.ParseIP(ip); p != nil && !r.Net.Contains(p) {
				add("err", "net.range", fmt.Sprintf("address range %s - %s is not in the subnet of %s (%s)", s.Network.Full.RangeStart, s.Network.Full.RangeEnd, r.Iface, r.Net), "range", s.Network.Full.RangeStart+" - "+s.Network.Full.RangeEnd, "subnet", r.Net.String())
				break
			}
		}
	}
	if free, err := fsutil.FreeBytes(a.cfg.DataDir); err == nil && free < 5<<30 {
		add("warn", "disk.low", fmt.Sprintf("only %d MB free for images", free>>20), "free", fmt.Sprintf("%d MB", free>>20))
	}
	if !a.images.Has7z() {
		add("warn", "tools.7z", "7-Zip is not installed: ISO import is not possible")
	}
	return out
}

// clientView is a boot client with its menu entry's label.
type clientView struct {
	clients.Client
	EntryLabel string `json:"entryLabel,omitempty"`
}

func (a *App) entryLabel(id string) string {
	for _, e := range a.settings.Get().Menu.Entries {
		if e.ID == id {
			return e.Label
		}
	}
	return ""
}

func (a *App) entryIsLocal(id string) bool {
	for _, e := range a.settings.Get().Menu.Entries {
		if e.ID == id {
			return e.Type == settings.EntryLocal
		}
	}
	return false
}

func (a *App) clientList() []clientView {
	out := []clientView{}
	for _, c := range a.clients.List() {
		out = append(out, clientView{Client: c, EntryLabel: a.entryLabel(c.Entry)})
	}
	return out
}
