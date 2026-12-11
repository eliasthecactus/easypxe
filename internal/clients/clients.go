// Package clients follows boot clients through the steps of a network boot
// (DHCP, loader, menu, chosen entry, installer, finished) for the dashboard.
// Snapshot and Restore let the app keep the list across restarts.
package clients

import (
	"encoding/json"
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
	Model     string     `json:"model,omitempty"`  // SMBIOS manufacturer and product
	Serial    string     `json:"serial,omitempty"` // SMBIOS serial number
	Rule      string     `json:"rule,omitempty"`   // boot rule or decision of the last menu
	// Pending is the automatic install started on this PC and not yet
	// reported finished (with "boot from disk after the install", the PC
	// boots from its disk meanwhile: Windows Setup reboots several times).
	Pending      string     `json:"pending,omitempty"`
	PendingSince *time.Time `json:"pendingSince,omitempty"`
	First        time.Time  `json:"first"`
	Last         time.Time  `json:"last"`

	installing time.Time // last time an installer fetched its files
	localUntil time.Time // chose "local disk": firmware boot requests are not answered until then
}

// LocalSkip is how long the firmware boot requests of a client that chose
// "local disk" stay unanswered. On UEFI, iPXE's exit hands back to the
// firmware, which would otherwise try the next network boot option first.
const LocalSkip = time.Minute

// An install report is linked to the client that started an installer
// within this time, when it comes from an address we do not know.
const installWindow = 3 * time.Hour

type Tracker struct {
	mu   sync.Mutex
	now  func() time.Time
	byID map[string]*Client // MAC, or "ip:"+IP while the MAC is unknown
	byIP map[string]string  // IP -> key in byID
	// version counts changes, so the app saves only when something changed
	version uint64

	// OnFinished, if set, is called (outside the lock) for every install
	// report with the client it was linked to.
	OnFinished func(Client)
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
	t.version++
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
// local is true for a "boot from local disk" entry.
// Choice is the kind of menu entry a client chose.
type Choice int

const (
	ChoseOther     Choice = iota
	ChoseLocal            // boot from disk, chosen in the menu
	ChoseAutoLocal        // boot from disk, decided by easypxe (keeps a pending install)
	ChoseInstall          // an automatic install (image with a profile)
)

// Chose records the menu entry a client chose.
func (t *Tracker) Chose(mac, ip, entry string, kind Choice) {
	if t == nil || mac == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.version++
	c := t.get(mac)
	c.MAC = mac
	t.setIP(mac, ip)
	now := t.now()
	c.Entry = entry
	c.Stage, c.Detail, c.Last = StageBooting, "", now
	if kind == ChoseAutoLocal && c.Pending != "" {
		// a restart during an install: the install goes on from the disk
		c.Entry, c.Stage, c.Detail = c.Pending, StageInstalling, "local disk"
	}
	c.localUntil = time.Time{}
	switch kind {
	case ChoseLocal, ChoseAutoLocal:
		c.localUntil = now.Add(LocalSkip)
	}
	switch kind {
	case ChoseInstall:
		c.Pending, c.PendingSince = entry, &now
	case ChoseAutoLocal:
	default:
		c.Pending, c.PendingSince = "", nil
	}
}

// PendingInstall reports the automatic install running on mac, if one
// started less than installWindow ago and did not report back yet.
func (t *Tracker) PendingInstall(mac string) (string, bool) {
	if t == nil || mac == "" {
		return "", false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	c := t.byID[mac]
	if c == nil || c.Pending == "" || c.PendingSince == nil || t.now().Sub(*c.PendingSince) > installWindow {
		return "", false
	}
	return c.Pending, true
}

// ClearPending forgets the pending install of mac ("" = of all clients).
func (t *Tracker) ClearPending(mac string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, c := range t.byID {
		if (mac == "" || k == mac) && c.Pending != "" {
			c.Pending, c.PendingSince = "", nil
			t.version++
		}
	}
}

// Describe stores what iPXE reported about a client when it loaded the menu.
func (t *Tracker) Describe(mac, ip, model, serial, rule string) {
	if t == nil || mac == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.version++
	c := t.get(mac)
	c.MAC = mac
	t.setIP(mac, ip)
	c.Model, c.Serial, c.Rule = model, serial, rule
}

// SkipBoot reports whether the firmware boot requests of mac should stay
// unanswered because it just chose to boot from its local disk.
func (t *Tracker) SkipBoot(mac string) bool {
	if t == nil || mac == "" {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	c := t.byID[mac]
	return c != nil && t.now().Before(c.localUntil)
}

// Finished records an install report from ip.
func (t *Tracker) Finished(ip, host string) {
	if t == nil || ip == "" {
		return
	}
	t.mu.Lock()
	c := t.finished(ip, host)
	cb := t.OnFinished
	t.mu.Unlock()
	if cb != nil {
		cb(c)
	}
}

func (t *Tracker) finished(ip, host string) Client {
	t.version++
	// The installed system may have a new address: fall back to the
	// client that started an installer most recently.
	now := t.now()
	key, ok := t.byIP[ip]
	if !ok {
		var best *Client
		since := func(c *Client) time.Time {
			if c.PendingSince != nil && c.PendingSince.After(c.installing) {
				return *c.PendingSince
			}
			return c.installing
		}
		for k, c := range t.byID {
			if s := since(c); !s.IsZero() && now.Sub(s) < installWindow && (best == nil || s.After(since(best))) {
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
	c.Pending, c.PendingSince = "", nil
	if c.IP == "" {
		c.IP = ip
	}
	return *c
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

// record is what Snapshot keeps of a client, private fields included.
type record struct {
	Key string `json:"key"`
	Client
	Installing time.Time `json:"installing,omitempty"`
}

// Snapshot returns the clients as JSON and a version number that changes
// with every update (save only when it differs from the last one saved).
func (t *Tracker) Snapshot() ([]byte, uint64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	recs := make([]record, 0, len(t.byID))
	for k, c := range t.byID {
		recs = append(recs, record{Key: k, Client: *c, Installing: c.installing})
	}
	sort.Slice(recs, func(i, j int) bool { return recs[i].Key < recs[j].Key })
	b, _ := json.Marshal(recs)
	return b, t.version
}

// Version changes with every update.
func (t *Tracker) Version() uint64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.version
}

// Restore loads clients saved with Snapshot (at startup).
func (t *Tracker) Restore(b []byte) error {
	var recs []record
	if err := json.Unmarshal(b, &recs); err != nil {
		return err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, r := range recs {
		if r.Key == "" {
			continue
		}
		c := r.Client
		c.installing = r.Installing
		t.byID[r.Key] = &c
		if c.IP != "" {
			t.byIP[c.IP] = r.Key
		}
	}
	for len(t.byID) > maxClients {
		t.prune()
	}
	return nil
}
