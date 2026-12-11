// Package settings holds everything the admin configures in the web UI.
package settings

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"
	"sync"

	"github.com/eliasthecactus/easypxe/internal/store"
)

const (
	ModeProxy = "proxy" // answer only PXE clients, the existing DHCP server hands out IPs
	ModeFull  = "full"  // easypxe is the DHCP server
	ModeOff   = "off"   // no DHCP, admin sets options 66/67 elsewhere

	LoaderIPXE    = "ipxe"    // ipxe.efi: iPXE's own NIC drivers
	LoaderSNPOnly = "snponly" // snponly.efi: uses the firmware's network stack
)

type Settings struct {
	Network Network `json:"network"`
	Menu    Menu    `json:"menu"`
}

type Network struct {
	Interface string `json:"interface"` // "" = automatic
	ServerIP  string `json:"serverIp"`  // "" = first IPv4 of the interface
	Mode      string `json:"mode"`
	EFILoader string `json:"efiLoader"`
	// SecureBoot hands UEFI clients the Microsoft-signed shim and the
	// signed iPXE, so they boot with Secure Boot on (and off).
	SecureBoot bool     `json:"secureBoot"`
	Full       FullDHCP `json:"full"`
}

type FullDHCP struct {
	RangeStart   string   `json:"rangeStart"`
	RangeEnd     string   `json:"rangeEnd"`
	Netmask      string   `json:"netmask"`
	Gateway      string   `json:"gateway"`
	DNS          []string `json:"dns"`
	Domain       string   `json:"domain"`
	LeaseMinutes int      `json:"leaseMinutes"`
}

type Menu struct {
	Title      string      `json:"title"`
	TimeoutSec int         `json:"timeoutSec"` // 0 = wait forever
	DefaultID  string      `json:"defaultId"`
	Entries    []MenuEntry `json:"entries"`
	// LocalAfterInstall boots a PC from its disk once an automatic install
	// on it has started (Windows reboots during setup) or finished, until
	// someone clicks "Reinstall" for it.
	LocalAfterInstall bool       `json:"localAfterInstall"`
	Rules             []BootRule `json:"rules"`
}

// UnmarshalJSON turns LocalAfterInstall on when the key is missing:
// settings, backups and API clients from before v0.3 do not know it.
func (m *Menu) UnmarshalJSON(b []byte) error {
	type plain Menu
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(b, &keys); err != nil {
		return err
	}
	p := plain(*m)
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	if _, ok := keys["localAfterInstall"]; !ok {
		p.LocalAfterInstall = true
	}
	*m = Menu(p)
	return nil
}

// Rule actions.
const (
	ActionDefault = "default" // menu with this default entry (and timeout)
	ActionBoot    = "boot"    // start the entry without the menu
	ActionLocal   = "local"   // boot the local disk without the menu
	ActionMenu    = "menu"    // menu without a timeout
)

// Rule fields a condition can test. iPXE reports them when it loads the menu.
const (
	FieldMAC          = "mac"          // 00:1a:2b:*, or a prefix
	FieldIP           = "ip"           // 10.0.0.0/24, 10.0.0.5, 10.0.0.10-10.0.0.50
	FieldFirmware     = "firmware"     // bios, uefi
	FieldArch         = "arch"         // x86, arm64
	FieldManufacturer = "manufacturer" // SMBIOS, e.g. "HP", "Dell Inc."
	FieldProduct      = "product"      // SMBIOS model, e.g. "HP EliteBook 8*"
	FieldSerial       = "serial"
	FieldUUID         = "uuid"
	FieldAsset        = "asset" // asset tag
)

var ruleFields = map[string]bool{FieldMAC: true, FieldIP: true, FieldFirmware: true, FieldArch: true,
	FieldManufacturer: true, FieldProduct: true, FieldSerial: true, FieldUUID: true, FieldAsset: true}

// BootRule picks the boot of the PCs it matches: all conditions must match
// (none = every PC). The first enabled rule that matches wins.
type BootRule struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Enabled    bool        `json:"enabled"`
	Match      []RuleMatch `json:"match"`
	Action     string      `json:"action"`
	EntryID    string      `json:"entryId,omitempty"`
	TimeoutSec int         `json:"timeoutSec,omitempty"` // default action: 0 = menu timeout
}

// RuleMatch is one condition. Value may list alternatives with commas;
// * and ? are wildcards; case does not matter.
type RuleMatch struct {
	Field string `json:"field"`
	Value string `json:"value"`
}

const (
	EntryLocal  = "local"
	EntryShell  = "shell"
	EntryReboot = "reboot"
	EntryCustom = "custom" // raw iPXE commands
	EntryImage  = "image"  // install an imported image (with an optional profile)
	EntryHeader = "header" // a heading line, not selectable
)

type MenuEntry struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Type    string `json:"type"`
	Enabled bool   `json:"enabled"`
	Script  string `json:"script,omitempty"`

	ImageID   string `json:"imageId,omitempty"`
	Edition   int    `json:"edition,omitempty"`   // Windows: WIM index
	ProfileID string `json:"profileId,omitempty"` // "" = manual install
	Args      string `json:"args,omitempty"`      // Linux: extra kernel arguments
}

func Defaults() Settings {
	return Settings{
		Network: Network{
			Mode:      ModeProxy,
			EFILoader: LoaderIPXE,
			Full:      FullDHCP{Netmask: "255.255.255.0", LeaseMinutes: 60, DNS: []string{}},
		},
		Menu: Menu{
			Title:      "easypxe",
			TimeoutSec: 20,
			DefaultID:  "local",
			Rules:      []BootRule{},
			// on for new installs: a PC that was installed boots from its disk
			LocalAfterInstall: true,
			Entries: []MenuEntry{
				{ID: "local", Label: "Boot from local disk", Type: EntryLocal, Enabled: true},
				{ID: "shell", Label: "iPXE shell", Type: EntryShell, Enabled: true},
				{ID: "reboot", Label: "Reboot", Type: EntryReboot, Enabled: true},
			},
		},
	}
}

var (
	idRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	refRe = regexp.MustCompile(`^[0-9a-f]{8}$`)
)

// ValidationError carries a field path so the UI can mark the input.
type ValidationError struct{ Field, Msg string }

func (e *ValidationError) Error() string { return e.Field + ": " + e.Msg }

func verr(field, format string, args ...any) error {
	return &ValidationError{Field: field, Msg: fmt.Sprintf(format, args...)}
}

func ipv4(s string) net.IP {
	ip := net.ParseIP(strings.TrimSpace(s))
	if ip == nil {
		return nil
	}
	return ip.To4()
}

func (n *Network) Validate() error {
	switch n.Mode {
	case ModeProxy, ModeFull, ModeOff:
	default:
		return verr("mode", "must be proxy, full or off")
	}
	switch n.EFILoader {
	case LoaderIPXE, LoaderSNPOnly:
	default:
		return verr("efiLoader", "must be ipxe or snponly")
	}
	if n.Interface != "" && !regexp.MustCompile(`^[A-Za-z0-9._@:-]{1,32}$`).MatchString(n.Interface) {
		return verr("interface", "invalid interface name")
	}
	if n.ServerIP != "" && ipv4(n.ServerIP) == nil {
		return verr("serverIp", "not an IPv4 address")
	}
	if n.Mode == ModeFull {
		return n.Full.Validate()
	}
	return nil
}

func (f *FullDHCP) Validate() error {
	start, end, mask := ipv4(f.RangeStart), ipv4(f.RangeEnd), ipv4(f.Netmask)
	if start == nil {
		return verr("full.rangeStart", "not an IPv4 address")
	}
	if end == nil {
		return verr("full.rangeEnd", "not an IPv4 address")
	}
	if mask == nil {
		return verr("full.netmask", "not an IPv4 netmask")
	}
	if ones, bits := net.IPMask(mask).Size(); bits == 0 || ones < 8 || ones > 30 {
		return verr("full.netmask", "must be a netmask between /8 and /30")
	}
	if bytes.Compare(start, end) > 0 {
		return verr("full.rangeEnd", "must not be lower than the range start")
	}
	if !start.Mask(net.IPMask(mask)).Equal(end.Mask(net.IPMask(mask))) {
		return verr("full.rangeEnd", "range start and end must be in the same subnet")
	}
	if size := binary.BigEndian.Uint32(end) - binary.BigEndian.Uint32(start) + 1; size > 65536 {
		return verr("full.rangeEnd", "range is too large (max 65536 addresses)")
	}
	if f.Gateway != "" && ipv4(f.Gateway) == nil {
		return verr("full.gateway", "not an IPv4 address")
	}
	if len(f.DNS) > 3 {
		return verr("full.dns", "at most 3 DNS servers")
	}
	for _, d := range f.DNS {
		if ipv4(d) == nil {
			return verr("full.dns", "%q is not an IPv4 address", d)
		}
	}
	if f.Domain != "" && !regexp.MustCompile(`^[A-Za-z0-9.-]{1,253}$`).MatchString(f.Domain) {
		return verr("full.domain", "invalid domain name")
	}
	if f.LeaseMinutes < 5 || f.LeaseMinutes > 10080 {
		return verr("full.leaseMinutes", "must be between 5 and 10080 minutes")
	}
	return nil
}

func (m *Menu) Validate() error {
	if strings.TrimSpace(m.Title) == "" || len(m.Title) > 60 || strings.ContainsAny(m.Title, "\r\n") {
		return verr("title", "1 to 60 characters, one line")
	}
	if m.TimeoutSec < 0 || m.TimeoutSec > 3600 {
		return verr("timeoutSec", "must be between 0 and 3600 seconds")
	}
	if len(m.Entries) == 0 {
		return verr("entries", "the menu needs at least one entry")
	}
	if len(m.Entries) > 100 {
		return verr("entries", "at most 100 entries")
	}
	seen := map[string]bool{}
	defaultOK := m.DefaultID == ""
	for i, e := range m.Entries {
		f := fmt.Sprintf("entries.%d", i)
		if !idRe.MatchString(e.ID) {
			return verr(f+".id", "lowercase letters, digits and dashes, max 32")
		}
		if seen[e.ID] {
			return verr(f+".id", "duplicate id %q", e.ID)
		}
		if strings.HasPrefix(e.ID, "easypxe") {
			return verr(f+".id", "ids starting with easypxe are reserved")
		}
		seen[e.ID] = true
		if strings.TrimSpace(e.Label) == "" || len(e.Label) > 80 || strings.ContainsAny(e.Label, "\r\n") {
			return verr(f+".label", "1 to 80 characters, one line")
		}
		switch e.Type {
		case EntryLocal, EntryShell, EntryReboot:
		case EntryCustom:
			if strings.TrimSpace(e.Script) == "" {
				return verr(f+".script", "a custom entry needs iPXE commands")
			}
			if len(e.Script) > 16384 {
				return verr(f+".script", "at most 16 KB")
			}
		case EntryImage:
			if !refRe.MatchString(e.ImageID) {
				return verr(f+".imageId", "choose an image")
			}
			if e.ProfileID != "" && !refRe.MatchString(e.ProfileID) {
				return verr(f+".profileId", "invalid profile")
			}
			if e.Edition < 0 || e.Edition > 1000 {
				return verr(f+".edition", "invalid edition")
			}
			if len(e.Args) > 512 || strings.ContainsAny(e.Args, "\r\n") {
				return verr(f+".args", "one line, at most 512 characters")
			}
		case EntryHeader:
			if e.ID == m.DefaultID {
				return verr("defaultId", "a heading cannot be the default entry")
			}
		default:
			return verr(f+".type", "unknown entry type %q", e.Type)
		}
		if e.Type != EntryImage {
			m.Entries[i].ImageID, m.Entries[i].ProfileID, m.Entries[i].Edition, m.Entries[i].Args = "", "", 0, ""
		}
		if e.ID == m.DefaultID && e.Enabled {
			defaultOK = true
		}
	}
	if !defaultOK {
		return verr("defaultId", "the default entry must exist and be enabled")
	}
	return m.validateRules()
}

func (m *Menu) validateRules() error {
	if m.Rules == nil {
		m.Rules = []BootRule{}
	}
	if len(m.Rules) > 100 {
		return verr("rules", "at most 100 rules")
	}
	bootable := map[string]bool{}
	for _, e := range m.Entries {
		if e.Enabled && e.Type != EntryHeader {
			bootable[e.ID] = true
		}
	}
	seen := map[string]bool{}
	for i := range m.Rules {
		r := &m.Rules[i]
		f := fmt.Sprintf("rules.%d", i)
		r.Name = strings.TrimSpace(r.Name)
		if !idRe.MatchString(r.ID) || seen[r.ID] {
			return verr(f+".id", "invalid or duplicate rule id")
		}
		seen[r.ID] = true
		if r.Name == "" || len(r.Name) > 60 || strings.ContainsAny(r.Name, "\r\n") {
			return verr(f+".name", "1 to 60 characters, one line")
		}
		if r.Match == nil {
			r.Match = []RuleMatch{}
		}
		if len(r.Match) > 10 {
			return verr(f+".match", "at most 10 conditions")
		}
		for j := range r.Match {
			c := &r.Match[j]
			c.Value = strings.TrimSpace(c.Value)
			cf := fmt.Sprintf("%s.match.%d", f, j)
			if !ruleFields[c.Field] {
				return verr(cf+".field", "unknown field")
			}
			if c.Value == "" || len(c.Value) > 500 || ctrl(c.Value) {
				return verr(cf+".value", "1 to 500 characters, one line")
			}
			if err := checkRuleValue(c.Field, c.Value); err != nil {
				return verr(cf+".value", "%s", err)
			}
		}
		switch r.Action {
		case ActionDefault, ActionBoot:
			if !bootable[r.EntryID] {
				return verr(f+".entryId", "choose an enabled menu entry")
			}
		case ActionLocal, ActionMenu:
			r.EntryID = ""
		default:
			return verr(f+".action", "unknown action")
		}
		if r.Action != ActionDefault {
			r.TimeoutSec = 0
		}
		if r.TimeoutSec < 0 || r.TimeoutSec > 3600 {
			return verr(f+".timeoutSec", "must be between 0 and 3600 seconds")
		}
	}
	return nil
}

func ctrl(s string) bool {
	for _, r := range s {
		if r < 32 || r == 127 {
			return true
		}
	}
	return false
}

func checkRuleValue(field, value string) error {
	for _, v := range strings.Split(value, ",") {
		v = strings.TrimSpace(v)
		switch field {
		case FieldFirmware:
			if v != "bios" && v != "uefi" {
				return errors.New("bios or uefi")
			}
		case FieldArch:
			if v != "x86" && v != "arm64" {
				return errors.New("x86 or arm64")
			}
		case FieldIP:
			if _, ok := ParseIPMatch(v); !ok {
				return fmt.Errorf("%q is not an IP address, network (10.0.0.0/24) or range (10.0.0.10-10.0.0.50)", v)
			}
		}
	}
	return nil
}

// ParseIPMatch parses one IP condition into a function.
func ParseIPMatch(v string) (func(net.IP) bool, bool) {
	if _, n, err := net.ParseCIDR(v); err == nil && n.IP.To4() != nil {
		return n.Contains, true
	}
	if a, b, ok := strings.Cut(v, "-"); ok {
		lo, hi := ipv4(a), ipv4(b)
		if lo == nil || hi == nil || bytes.Compare(lo, hi) > 0 {
			return nil, false
		}
		return func(ip net.IP) bool {
			ip = ip.To4()
			return ip != nil && bytes.Compare(ip, lo) >= 0 && bytes.Compare(ip, hi) <= 0
		}, true
	}
	if one := ipv4(v); one != nil {
		return func(ip net.IP) bool { return one.Equal(ip) }, true
	}
	return nil, false
}

// Manager loads, validates, stores and broadcasts settings.
type Manager struct {
	// Check, if set, validates references (images, profiles) in a menu.
	Check func(Menu) error

	st   *store.Store
	mu   sync.RWMutex
	cur  Settings
	subs []func(Settings)
}

const storeKey = "settings"

// Load reads the settings from the store, or creates them from defaults
// (with the interface/IP from the environment as starting values).
func Load(st *store.Store, envIface, envIP string) (*Manager, error) {
	s := Defaults()
	found, err := st.GetJSON(storeKey, &s)
	if err != nil {
		return nil, fmt.Errorf("load settings: %w", err)
	}
	if !found {
		s.Network.Interface = envIface
		s.Network.ServerIP = envIP
		if err := st.PutJSON(storeKey, s); err != nil {
			return nil, err
		}
	}
	return &Manager{st: st, cur: s}, nil
}

func (m *Manager) Get() Settings {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s := m.cur
	s.Menu.Entries = append([]MenuEntry(nil), m.cur.Menu.Entries...)
	s.Menu.Rules = make([]BootRule, len(m.cur.Menu.Rules))
	for i, r := range m.cur.Menu.Rules {
		r.Match = append([]RuleMatch{}, r.Match...)
		s.Menu.Rules[i] = r
	}
	s.Network.Full.DNS = append([]string{}, m.cur.Network.Full.DNS...)
	return s
}

// OnChange registers fn, called (synchronously) after every successful update.
func (m *Manager) OnChange(fn func(Settings)) {
	m.mu.Lock()
	m.subs = append(m.subs, fn)
	m.mu.Unlock()
}

func (m *Manager) update(fn func(*Settings) error) error {
	m.mu.Lock()
	next := m.cur
	if err := fn(&next); err != nil {
		m.mu.Unlock()
		return err
	}
	if err := m.st.PutJSON(storeKey, next); err != nil {
		m.mu.Unlock()
		return fmt.Errorf("save settings: %w", err)
	}
	m.cur = next
	subs := append([]func(Settings){}, m.subs...)
	m.mu.Unlock()
	s := m.Get()
	for _, fn := range subs {
		fn(s)
	}
	return nil
}

func (m *Manager) SetNetwork(n Network) error {
	n.Interface = strings.TrimSpace(n.Interface)
	n.ServerIP = strings.TrimSpace(n.ServerIP)
	if err := n.Validate(); err != nil {
		return err
	}
	return m.update(func(s *Settings) error { s.Network = n; return nil })
}

func (m *Manager) SetMenu(mn Menu) error {
	if err := mn.Validate(); err != nil {
		return err
	}
	if m.Check != nil {
		if err := m.Check(mn); err != nil {
			return err
		}
	}
	return m.update(func(s *Settings) error { s.Menu = mn; return nil })
}

// IsValidation reports whether err is a field validation error.
func IsValidation(err error) (*ValidationError, bool) {
	var v *ValidationError
	ok := errors.As(err, &v)
	return v, ok
}
