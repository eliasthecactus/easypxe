// Package clients follows boot clients through the steps of a network boot
// (DHCP, loader, menu, chosen entry, installer, finished) for the dashboard.
// It is kept in memory only.
package clients

import (
	"sort"
	"sync"
	"time"
)

const (
	StageDHCP       = "dhcp"
	StageLoader     = "loader"
	StageMenu       = "menu"
	StageBooting    = "booting"
	StageInstalling = "installing"
	StageFinished   = "finished"
)

var rank = map[string]int{StageDHCP: 1, StageLoader: 2, StageMenu: 3, StageBooting: 4, StageInstalling: 5, StageFinished: 6}

// A step back (a new boot) is accepted after this long without activity.
const restartAfter = 3 * time.Minute

const maxClients = 200

type Client struct {
	MAC       string     `json:"mac,omitempty"`
	IP        string     `json:"ip,omitempty"`
	Firmware  string     `json:"firmware,omitempty"` // BIOS, UEFI x64, ...
	Stage     string     `json:"stage"`
	Entry     string     `json:"entry,omitempty"`  // menu entry id chosen last
	Detail    string     `json:"detail,omitempty"` // last file or step
	Host      string     `json:"host,omitempty"`   // name from the last install report
	Installed *time.Time `json:"installed,omitempty"`
	First     time.Time  `json:"first"`
	Last      time.Time  `json:"last"`

	installing time.Time // last time an installer fetched its files
}

// An install report is linked to the client that started an installer
// within this time, when it comes from an address we do not know.
const installWindow = 3 * time.Hour

type Tracker struct {
	mu   sync.Mutex
	now  func() time.Time
	byID map[string]*Client // MAC, or "ip:"+IP while the MAC is unknown
	byIP map[string]string  // IP -> key in byID
}

func New() *Tracker {
	return &Tracker{now: time.Now, byID: map[string]*Client{}, byIP: map[string]string{}}
}

func (t *Tracker) get(key string) *Client {
	c := t.byID[key]
	if c == nil {
		now := t.now()
		c = &Client{First: now, Last: now}
		t.byID[key] = c
		t.prune()
	}
	return c
}

// prune drops the oldest clients above maxClients.
func (t *Tracker) prune() {
	if len(t.byID) <= maxClients {
		return
	}
	oldestKey, oldest := "", time.Time{}
	for k, c := range t.byID {
		if oldestKey == "" || c.Last.Before(oldest) {
			oldestKey, oldest = k, c.Last
		}
	}
	if c := t.byID[oldestKey]; c != nil && c.IP != "" && t.byIP[c.IP] == oldestKey {
		delete(t.byIP, c.IP)
	}
	delete(t.byID, oldestKey)
}

// setIP links ip to key, moving a client that was only known by its IP.
func (t *Tracker) setIP(key, ip string) {
	if ip == "" {
		return
	}
	c := t.byID[key]
	if old, ok := t.byIP[ip]; ok && old != key {
		if o := t.byID[old]; o != nil && old == "ip:"+ip {
			// merge what we knew by IP into the MAC entry
			if rank[o.Stage] > rank[c.Stage] || o.Last.After(c.Last) {
				c.Stage, c.Detail = o.Stage, o.Detail
			}
			if c.Entry == "" {
				c.Entry = o.Entry
			}
			if o.First.Before(c.First) {
				c.First = o.First
			}
			delete(t.byID, old)
		}
	}
	if c.IP != "" && c.IP != ip && t.byIP[c.IP] == key {
		delete(t.byIP, c.IP)
	}
	c.IP = ip
	t.byIP[ip] = key
}

func (t *Tracker) keyForIP(ip string) string {
	if k, ok := t.byIP[ip]; ok {
		return k
	}
	k := "ip:" + ip
	t.byIP[ip] = k
	t.get(k).IP = ip
	return k
}

func (t *Tracker) advance(c *Client, stage, detail string) {
	now := t.now()
	if stage == StageInstalling {
		c.installing = now
	}
	if c.Stage == "" || rank[stage] >= rank[c.Stage] || c.Stage == StageFinished || now.Sub(c.Last) > restartAfter {
		c.Stage = stage
		c.Detail = detail
	}
	c.Last = now
}

// DHCP records a boot client's DHCP request. ip may be empty (proxyDHCP).
func (t *Tracker) DHCP(mac, ip, firmware string) {
	if t == nil || mac == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	c := t.get(mac)
	c.MAC = mac
	if firmware != "" {
		c.Firmware = firmware
	}
	t.setIP(mac, ip)
	t.advance(c, StageDHCP, "")
}

// Seen records a step of the client at ip.
func (t *Tracker) Seen(ip, stage, detail string) {
	if t == nil || ip == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.advance(t.get(t.keyForIP(ip)), stage, detail)
}

// Chose records the menu entry a client picked (iPXE tells us its MAC).
func (t *Tracker) Chose(mac, ip, entry string) {
	if t == nil || mac == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	c := t.get(mac)
	c.MAC = mac
	t.setIP(mac, ip)
	c.Entry = entry
	now := t.now()
	c.Stage, c.Detail, c.Last = StageBooting, "", now
}

// Finished records an install report from ip.
func (t *Tracker) Finished(ip, host string) {
	if t == nil || ip == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	// The installed system may have a new address: fall back to the
	// client that started an installer most recently.
	now := t.now()
	key, ok := t.byIP[ip]
	if !ok {
		var best *Client
		for k, c := range t.byID {
			if !c.installing.IsZero() && now.Sub(c.installing) < installWindow && (best == nil || c.installing.After(best.installing)) {
				best, key = c, k
			}
		}
		if best == nil {
			key = t.keyForIP(ip)
		}
	}
	c := t.get(key)
	c.Stage, c.Detail, c.Last, c.Host, c.Installed = StageFinished, "", now, host, &now
	c.installing = time.Time{}
}

// List returns the clients, most recent first.
func (t *Tracker) List() []Client {
	if t == nil {
		return []Client{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]Client, 0, len(t.byID))
	for _, c := range t.byID {
		cc := *c
		out = append(out, cc)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Last.After(out[j].Last) })
	return out
}
