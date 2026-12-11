// Package profiles holds the unattend profiles (one form for Windows, one
// for Linux) and renders them into autounattend.xml, Ubuntu autoinstall,
// Debian preseed and kickstart. Profiles are per menu entry, never per host.
package profiles

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"sync"

	"github.com/eliasthecactus/easypxe/internal/store"
)

const (
	KindWindows = "windows"
	KindLinux   = "linux"

	KeyKMS    = "kms"    // generic KMS client key of the edition (published by Microsoft)
	KeyCustom = "custom" // own key
	KeyNone   = "none"   // no key in the answer file
)

type Profile struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Windows *Windows `json:"windows,omitempty"`
	Linux   *Linux   `json:"linux,omitempty"`
}

type Windows struct {
	UILanguage     string   `json:"uiLanguage"` // "" = language of the image
	Locale         string   `json:"locale"`
	Keyboard       string   `json:"keyboard"` // keyboard layout id (00000807); old profiles: a Keyboards id
	TimeZone       string   `json:"timeZone"`
	KeyMode        string   `json:"keyMode"`
	ProductKey     string   `json:"productKey"`
	WipeDisk       bool     `json:"wipeDisk"`
	AdminUser      string   `json:"adminUser"`
	AdminPassword  string   `json:"adminPassword"`
	ComputerPrefix string   `json:"computerPrefix"` // "" = random name
	NameMode       string   `json:"nameMode"`       // random, serial (prefix + serial number)
	RecoveryMB     int      `json:"recoveryMb"`     // WinRE partition, 0 = none
	SkipOOBE       bool     `json:"skipOobe"`
	Win11Bypass    bool     `json:"win11Bypass"`
	AutoLogon      bool     `json:"autoLogon"`
	FirstLogon     []string `json:"firstLogon"`
	Report         bool     `json:"report"`
	RawXML         string   `json:"rawXml"`

	// Accounts and policies
	PasswordNeverExpires bool `json:"passwordNeverExpires"`
	// System
	NoAutoBitLocker bool     `json:"noAutoBitLocker"` // no automatic device encryption
	RemoteDesktop   bool     `json:"remoteDesktop"`   // allow RDP and open the firewall
	AllowPSScripts  bool     `json:"allowPsScripts"`  // execution policy RemoteSigned
	LongPaths       bool     `json:"longPaths"`       // paths over 260 characters
	NoEdgeFirstRun  bool     `json:"noEdgeFirstRun"`  // Edge without its welcome pages
	NoWidgets       bool     `json:"noWidgets"`       // no news and interests / widgets
	NoSuggestions   bool     `json:"noSuggestions"`   // no suggested apps, tips and ads
	NoBingSearch    bool     `json:"noBingSearch"`    // Start search without web results
	ShowFileExt     bool     `json:"showFileExt"`     // show file name extensions
	LaunchToThisPC  bool     `json:"launchToThisPc"`  // Explorer opens "This PC"
	TaskbarLeft     bool     `json:"taskbarLeft"`     // Windows 11: Start button on the left
	HideTaskView    bool     `json:"hideTaskView"`    // no Task View button
	ClassicMenu     bool     `json:"classicMenu"`     // Windows 11: full context menu
	TaskbarSearch   string   `json:"taskbarSearch"`   // "" (default), hide, icon, box
	RemoveApps      []string `json:"removeApps"`      // ids from Lists().Apps
	Wifi            *Wifi    `json:"wifi,omitempty"`
	// PowerShell scripts: as SYSTEM during setup, at the first logon (of
	// the local admin), and at the first logon of every new user.
	ScriptSystem     string `json:"scriptSystem"`
	ScriptFirstLogon string `json:"scriptFirstLogon"`
	ScriptUser       string `json:"scriptUser"`
}

// Wifi is a wireless network added during setup (for all users).
type Wifi struct {
	SSID     string `json:"ssid"`
	Password string `json:"password"`
	Auth     string `json:"auth"` // wpa2, wpa3, open
	Hidden   bool   `json:"hidden"`
}

const (
	NameRandom = "random"
	NameSerial = "serial"
)

type Linux struct {
	Locale       string   `json:"locale"`
	Keyboard     string   `json:"keyboard"`
	TimeZone     string   `json:"timeZone"`
	HostPrefix   string   `json:"hostPrefix"`
	User         string   `json:"user"`
	Password     string   `json:"password,omitempty"` // write only, stored as hash
	PasswordHash string   `json:"passwordHash"`
	SSHKeys      []string `json:"sshKeys"`
	Packages     []string `json:"packages"`
	Post         []string `json:"post"`
	Report       bool     `json:"report"`
	HostMode     string   `json:"hostMode"` // random, serial (prefix-serial from the firmware)

	// Disk
	Layout     string `json:"layout"`               // lvm, plain
	Disk       string `json:"disk"`                 // first, largest (largest non-USB disk)
	Encrypt    bool   `json:"encrypt"`              // LUKS, asks for the passphrase at boot
	Passphrase string `json:"passphrase,omitempty"` // for Encrypt
	// Software and system
	InstallType string   `json:"installType"` // minimal, server, desktop
	Mirror      string   `json:"mirror"`      // Debian/Ubuntu mirror URL, "" = default
	Proxy       string   `json:"proxy"`       // HTTP proxy for packages
	NTP         []string `json:"ntp"`         // time servers, none = distribution default
	AutoUpdates bool     `json:"autoUpdates"` // install security updates automatically
	Firewall    bool     `json:"firewall"`    // firewall on, SSH open
	SELinux     string   `json:"selinux"`     // RHEL: enforcing (default), permissive

	RawAutoinstall string `json:"rawAutoinstall"`
	RawPreseed     string `json:"rawPreseed"`
	RawKickstart   string `json:"rawKickstart"`
}

// Keyboard maps one choice in the UI to each installer's names.
type Keyboard struct {
	ID, Label                 string
	Windows                   string // input locale
	XLayout, XVariant         string // Ubuntu autoinstall + kickstart X layout
	Debian                    string // keyboard-configuration/xkb-keymap
	RHELConsole, RHELXLayouts string
}

var Keyboards = []Keyboard{
	{"ch", "Swiss German", "0807:00000807", "ch", "", "ch", "ch", "ch"},
	{"ch-fr", "Swiss French", "100c:0000100c", "ch", "fr", "ch(fr)", "ch-fr", "ch (fr)"},
	{"de", "German", "0407:00000407", "de", "", "de", "de", "de"},
	{"fr", "French", "040c:0000040c", "fr", "", "fr", "fr", "fr"},
	{"it", "Italian", "0410:00000410", "it", "", "it", "it", "it"},
	{"us", "English (US)", "0409:00000409", "us", "", "us", "us", "us"},
	{"gb", "English (UK)", "0809:00000809", "gb", "", "gb", "uk", "gb"},
	{"es", "Spanish", "040a:0000040a", "es", "", "es", "es", "es"},
	{"pt", "Portuguese", "0816:00000816", "pt", "", "pt", "pt-latin1", "pt"},
	{"br", "Portuguese (Brazil)", "0416:00010416", "br", "", "br", "br-abnt2", "br"},
	{"be", "Belgian", "080c:0000080c", "be", "", "be", "be-latin1", "be"},
	{"nl", "Dutch", "0413:00020409", "nl", "", "nl", "nl", "nl"},
	{"se", "Swedish", "041d:0000041d", "se", "", "se", "se-latin1", "se"},
	{"no", "Norwegian", "0414:00000414", "no", "", "no", "no", "no"},
	{"dk", "Danish", "0406:00000406", "dk", "", "dk", "dk", "dk"},
	{"fi", "Finnish", "040b:0000040b", "fi", "", "fi", "fi", "fi"},
	{"pl", "Polish", "0415:00000415", "pl", "", "pl", "pl2", "pl"},
	{"cz", "Czech", "0405:00000405", "cz", "", "cz", "cz-us-qwertz", "cz"},
	{"hu", "Hungarian", "040e:0000040e", "hu", "", "hu", "hu", "hu"},
	{"jp", "Japanese", "0411:00000411", "jp", "", "jp", "jp106", "jp"},
}

// LinuxLocales are the locales offered for Linux profiles (others can be
// set through the API).
var LinuxLocales = []string{"en_US.UTF-8", "en_GB.UTF-8", "de_CH.UTF-8", "de_DE.UTF-8", "de_AT.UTF-8",
	"fr_CH.UTF-8", "fr_FR.UTF-8", "fr_BE.UTF-8", "it_CH.UTF-8", "it_IT.UTF-8", "es_ES.UTF-8", "pt_PT.UTF-8",
	"pt_BR.UTF-8", "nl_NL.UTF-8", "nl_BE.UTF-8", "sv_SE.UTF-8", "nb_NO.UTF-8", "da_DK.UTF-8", "fi_FI.UTF-8",
	"pl_PL.UTF-8", "cs_CZ.UTF-8", "hu_HU.UTF-8", "ja_JP.UTF-8"}

func keyboard(id string) (Keyboard, bool) {
	for _, k := range Keyboards {
		if k.ID == id {
			return k, true
		}
	}
	return Keyboard{}, false
}

func DefaultWindows() *Windows {
	return &Windows{
		Locale: "de-CH", Keyboard: "00000807", TimeZone: "W. Europe Standard Time", KeyMode: KeyKMS,
		WipeDisk: true, AdminUser: "localadmin", SkipOOBE: true, Win11Bypass: true, NameMode: NameRandom,
		AutoLogon: true, FirstLogon: []string{}, Report: true, RemoveApps: []string{},
		PasswordNeverExpires: true, NoEdgeFirstRun: true, NoSuggestions: true, ShowFileExt: true,
	}
}

func DefaultLinux() *Linux {
	return &Linux{
		Locale: "en_US.UTF-8", Keyboard: "ch", TimeZone: "Europe/Zurich", User: "localadmin",
		SSHKeys: []string{}, Packages: []string{}, Post: []string{}, Report: true, NTP: []string{},
		HostMode: NameRandom, Layout: "lvm", Disk: "first", InstallType: "server", AutoUpdates: true,
	}
}

// ValidationError carries the field path for the UI.
type ValidationError struct{ Field, Msg string }

func (e *ValidationError) Error() string { return e.Field + ": " + e.Msg }

func verr(field, format string, args ...any) error {
	return &ValidationError{Field: field, Msg: fmt.Sprintf(format, args...)}
}

var (
	nameRe       = regexp.MustCompile(`^[^\x00-\x1f\x7f]{1,60}$`)
	langRe       = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8}){1,2}$`)
	winTZRe      = regexp.MustCompile(`^[A-Za-z0-9 .()+-]{1,64}$`)
	keyRe        = regexp.MustCompile(`^[A-Z0-9]{5}(-[A-Z0-9]{5}){4}$`)
	winUserRe    = regexp.MustCompile(`^[A-Za-z0-9._-]{1,20}$`)
	winPrefixRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,8}$`)
	linLocaleRe  = regexp.MustCompile(`^[a-z]{2,3}_[A-Z]{2}(\.UTF-8)?$`)
	linTZRe      = regexp.MustCompile(`^(UTC|[A-Za-z_]+(/[A-Za-z0-9_+-]+){1,2})$`)
	linUserRe    = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)
	hostPrefixRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,40}$`)
	pkgRe        = regexp.MustCompile(`^@?\^?[A-Za-z0-9][A-Za-z0-9.+_:-]{0,100}$`)
	sshKeyRe     = regexp.MustCompile(`^(ssh-(ed25519|rsa|dss)|ecdsa-sha2-nistp(256|384|521)|sk-(ssh-ed25519|ecdsa-sha2-nistp256)@openssh\.com) [A-Za-z0-9+/=]+( [^\x00-\x1f'"\\]{0,200})?$`)
	ctrlRe       = regexp.MustCompile(`[\x00-\x08\x0b-\x1f\x7f]`)
	urlRe        = regexp.MustCompile(`^https?://[A-Za-z0-9.-]+(:[0-9]{1,5})?(/[A-Za-z0-9._~/-]*)?$`)
	hostRe       = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
)

var reservedLinux = map[string]bool{"root": true, "admin": true, "daemon": true, "bin": true, "sys": true, "sync": true,
	"games": true, "man": true, "lp": true, "mail": true, "news": true, "uucp": true, "proxy": true, "www-data": true,
	"backup": true, "list": true, "irc": true, "nobody": true, "operator": true, "adm": true, "sudo": true, "wheel": true}

var reservedWindows = map[string]bool{"administrator": true, "guest": true, "defaultaccount": true, "wdagutilityaccount": true}

func oneLine(s string) bool { return !strings.ContainsAny(s, "\r\n") && !ctrlRe.MatchString(s) }

func trimList(in []string) []string {
	out := []string{}
	for _, s := range in {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (w *Windows) normalize() {
	w.UILanguage, w.Locale, w.TimeZone = strings.TrimSpace(w.UILanguage), strings.TrimSpace(w.Locale), strings.TrimSpace(w.TimeZone)
	w.ProductKey = strings.ToUpper(strings.TrimSpace(w.ProductKey))
	w.AdminUser, w.ComputerPrefix = strings.TrimSpace(w.AdminUser), strings.TrimSpace(w.ComputerPrefix)
	w.FirstLogon = trimList(w.FirstLogon)
	w.RawXML = strings.TrimSpace(w.RawXML)
	if k, ok := keyboard(w.Keyboard); ok { // profile from before v0.3
		_, w.Keyboard, _ = strings.Cut(k.Windows, ":")
	}
	w.Keyboard = strings.ToLower(strings.TrimSpace(w.Keyboard))
	if w.NameMode == "" {
		w.NameMode = NameRandom
	}
	w.RemoveApps = trimList(w.RemoveApps)
	w.ScriptSystem = strings.TrimSpace(w.ScriptSystem)
	w.ScriptFirstLogon = strings.TrimSpace(w.ScriptFirstLogon)
	w.ScriptUser = strings.TrimSpace(w.ScriptUser)
	if w.Wifi != nil {
		w.Wifi.SSID = strings.TrimSpace(w.Wifi.SSID)
		if w.Wifi.SSID == "" {
			w.Wifi = nil
		}
	}
}

func (w *Windows) Validate() error {
	if w.UILanguage != "" && !langRe.MatchString(w.UILanguage) {
		return verr("windows.uiLanguage", "language tag like en-US, or empty for the image language")
	}
	if w.UILanguage != "" && !hasOption(Lists().Languages, w.UILanguage) {
		return verr("windows.uiLanguage", "choose a language from the list")
	}
	if _, ok := winLocale(w.Locale); !ok {
		return verr("windows.locale", "choose a locale from the list")
	}
	if !hasOption(Lists().Keyboards, w.Keyboard) {
		return verr("windows.keyboard", "choose a keyboard from the list")
	}
	if !winTZRe.MatchString(w.TimeZone) || !hasOption(Lists().TimeZones, w.TimeZone) {
		return verr("windows.timeZone", "choose a time zone from the list")
	}
	switch w.NameMode {
	case NameRandom, NameSerial:
	default:
		return verr("windows.nameMode", "random or serial")
	}
	if w.RecoveryMB != 0 && (w.RecoveryMB < 500 || w.RecoveryMB > 4096) {
		return verr("windows.recoveryMb", "0 (none) or 500 to 4096 MB")
	}
	switch w.TaskbarSearch {
	case "", "hide", "icon", "box":
	default:
		return verr("windows.taskbarSearch", "unknown choice")
	}
	if len(w.RemoveApps) > 100 {
		return verr("windows.removeApps", "too many apps")
	}
	for _, id := range w.RemoveApps {
		if _, ok := winApp(id); !ok {
			return verr("windows.removeApps", "unknown app %q", id)
		}
	}
	if f := w.Wifi; f != nil {
		if len(f.SSID) > 32 || !oneLine(f.SSID) {
			return verr("windows.wifi.ssid", "1 to 32 characters")
		}
		switch f.Auth {
		case "open":
			f.Password = ""
		case "wpa2", "wpa3":
			if len(f.Password) < 8 || len(f.Password) > 63 || !oneLine(f.Password) {
				return verr("windows.wifi.password", "8 to 63 characters")
			}
		default:
			return verr("windows.wifi.auth", "wpa2, wpa3 or open")
		}
	}
	for f, s := range map[string]string{"windows.scriptSystem": w.ScriptSystem, "windows.scriptFirstLogon": w.ScriptFirstLogon, "windows.scriptUser": w.ScriptUser} {
		if len(s) > 64<<10 || strings.ContainsRune(s, 0) {
			return verr(f, "at most 64 KB of text")
		}
	}
	switch w.KeyMode {
	case KeyKMS, KeyNone:
		w.ProductKey = ""
	case KeyCustom:
		if !keyRe.MatchString(w.ProductKey) {
			return verr("windows.productKey", "format XXXXX-XXXXX-XXXXX-XXXXX-XXXXX")
		}
	default:
		return verr("windows.keyMode", "must be kms, custom or none")
	}
	if w.SkipOOBE || w.AdminUser != "" {
		if !winUserRe.MatchString(w.AdminUser) || reservedWindows[strings.ToLower(w.AdminUser)] {
			return verr("windows.adminUser", "1 to 20 letters, digits, . _ -; not a built-in account")
		}
		if w.AdminPassword == "" || len(w.AdminPassword) > 127 || !oneLine(w.AdminPassword) {
			return verr("windows.adminPassword", "required, one line, at most 127 characters")
		}
	}
	if w.AutoLogon && w.AdminUser == "" {
		return verr("windows.autoLogon", "auto logon needs the local admin account")
	}
	if w.ComputerPrefix != "" && (!winPrefixRe.MatchString(w.ComputerPrefix) || regexp.MustCompile(`^[0-9]+$`).MatchString(w.ComputerPrefix)) {
		return verr("windows.computerPrefix", "1 to 9 letters, digits or dashes, not only digits")
	}
	if len(w.FirstLogon) > 50 {
		return verr("windows.firstLogon", "at most 50 commands")
	}
	for _, c := range w.FirstLogon {
		if len(c) > 1024 || !oneLine(c) {
			return verr("windows.firstLogon", "each command one line, at most 1024 characters")
		}
	}
	if w.RawXML != "" {
		if len(w.RawXML) > 256<<10 {
			return verr("windows.rawXml", "at most 256 KB")
		}
		if err := checkXML(w.RawXML); err != nil {
			return verr("windows.rawXml", "not valid XML: %v", err)
		}
	}
	return nil
}

func checkXML(s string) error {
	d := xml.NewDecoder(strings.NewReader(strings.NewReplacer("{{easypxe}}", "x", "{{computername}}", "x").Replace(s)))
	for {
		_, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (l *Linux) normalize() {
	l.Locale, l.TimeZone = strings.TrimSpace(l.Locale), strings.TrimSpace(l.TimeZone)
	l.HostPrefix, l.User = strings.ToLower(strings.TrimSpace(l.HostPrefix)), strings.TrimSpace(l.User)
	l.SSHKeys, l.Packages = trimList(l.SSHKeys), trimList(l.Packages)
	l.Post = trimList(l.Post)
	l.NTP = trimList(l.NTP)
	l.Mirror, l.Proxy = strings.TrimSpace(l.Mirror), strings.TrimSpace(l.Proxy)
	for f, def := range map[*string]string{&l.HostMode: NameRandom, &l.Layout: "lvm", &l.Disk: "first", &l.InstallType: "server"} {
		if *f == "" {
			*f = def
		}
	}
	if !l.Encrypt {
		l.Passphrase = ""
	}
	l.RawAutoinstall, l.RawPreseed, l.RawKickstart = strings.TrimSpace(l.RawAutoinstall), strings.TrimSpace(l.RawPreseed), strings.TrimSpace(l.RawKickstart)
}

func (l *Linux) Validate() error {
	if !linLocaleRe.MatchString(l.Locale) {
		return verr("linux.locale", "locale like en_US.UTF-8")
	}
	if _, ok := keyboard(l.Keyboard); !ok {
		return verr("linux.keyboard", "unknown keyboard")
	}
	if !linTZRe.MatchString(l.TimeZone) {
		return verr("linux.timeZone", "time zone like Europe/Zurich")
	}
	checks := []struct {
		field, value string
		ok           []string
	}{
		{"linux.hostMode", l.HostMode, []string{NameRandom, NameSerial}},
		{"linux.layout", l.Layout, []string{"lvm", "plain"}},
		{"linux.disk", l.Disk, []string{"first", "largest"}},
		{"linux.installType", l.InstallType, []string{"minimal", "server", "desktop"}},
		{"linux.selinux", l.SELinux, []string{"", "enforcing", "permissive"}},
	}
	for _, c := range checks {
		found := false
		for _, o := range c.ok {
			found = found || c.value == o
		}
		if !found {
			return verr(c.field, "unknown choice")
		}
	}
	if l.Encrypt && (len(l.Passphrase) < 8 || len(l.Passphrase) > 127 || !oneLine(l.Passphrase) || strings.ContainsAny(l.Passphrase, `'"\$`+"`")) {
		return verr("linux.passphrase", "8 to 127 characters, without quotes, \\, $ and `")
	}
	if l.Mirror != "" && !urlRe.MatchString(l.Mirror) {
		return verr("linux.mirror", "a URL like http://ftp.ch.debian.org/debian")
	}
	if l.Proxy != "" && !urlRe.MatchString(l.Proxy) {
		return verr("linux.proxy", "a URL like http://proxy.example.com:3128")
	}
	if len(l.NTP) > 5 {
		return verr("linux.ntp", "at most 5 time servers")
	}
	for _, s := range l.NTP {
		if !hostRe.MatchString(s) {
			return verr("linux.ntp", "%q is not a host name or IP address", s)
		}
	}
	if l.HostPrefix != "" && !hostPrefixRe.MatchString(l.HostPrefix) {
		return verr("linux.hostPrefix", "lowercase letters, digits and dashes, at most 41")
	}
	if !linUserRe.MatchString(l.User) || reservedLinux[l.User] {
		return verr("linux.user", "lowercase user name, not a system name like root or admin")
	}
	if l.Password != "" && (len(l.Password) > 127 || !oneLine(l.Password)) {
		return verr("linux.password", "one line, at most 127 characters")
	}
	if l.Password == "" && l.PasswordHash == "" {
		return verr("linux.password", "a password is required")
	}
	if len(l.SSHKeys) > 20 {
		return verr("linux.sshKeys", "at most 20 keys")
	}
	for _, k := range l.SSHKeys {
		if !sshKeyRe.MatchString(k) {
			return verr("linux.sshKeys", "one OpenSSH public key per line (ssh-ed25519 AAAA... comment)")
		}
	}
	if len(l.Packages) > 100 {
		return verr("linux.packages", "at most 100 packages")
	}
	for _, p := range l.Packages {
		if !pkgRe.MatchString(p) {
			return verr("linux.packages", "%q is not a package name", p)
		}
	}
	total := 0
	for _, c := range l.Post {
		total += len(c)
		if strings.ContainsRune(c, 0) || strings.ContainsAny(c, "\r\n") {
			return verr("linux.post", "one command per line")
		}
	}
	if total > 64<<10 || len(l.Post) > 200 {
		return verr("linux.post", "at most 200 commands, 64 KB")
	}
	for f, raw := range map[string]string{"linux.rawAutoinstall": l.RawAutoinstall, "linux.rawPreseed": l.RawPreseed, "linux.rawKickstart": l.RawKickstart} {
		if len(raw) > 256<<10 || strings.ContainsRune(raw, 0) {
			return verr(f, "at most 256 KB of text")
		}
	}
	return nil
}

// Manager stores the profiles.
type Manager struct {
	st   *store.Store
	mu   sync.Mutex
	list []Profile
}

const storeKey = "profiles"

func Load(st *store.Store) (*Manager, error) {
	m := &Manager{st: st, list: []Profile{}}
	if _, err := st.GetJSON(storeKey, &m.list); err != nil {
		return nil, fmt.Errorf("load profiles: %w", err)
	}
	return m, nil
}

func (m *Manager) List() []Profile {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Profile{}, m.list...)
}

func (m *Manager) Get(id string) (Profile, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.list {
		if p.ID == id {
			return p, true
		}
	}
	return Profile{}, false
}

func newID() string {
	b := make([]byte, 4)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Prepare normalizes and validates p; for Linux it hashes a new password
// (keeping the old hash when no new password is given).
func (m *Manager) Prepare(p *Profile) error {
	p.Name = strings.TrimSpace(p.Name)
	if !nameRe.MatchString(p.Name) {
		return verr("name", "1 to 60 characters, one line")
	}
	switch p.Kind {
	case KindWindows:
		if p.Windows == nil {
			return verr("windows", "missing Windows settings")
		}
		p.Linux = nil
		p.Windows.normalize()
		return p.Windows.Validate()
	case KindLinux:
		if p.Linux == nil {
			return verr("linux", "missing Linux settings")
		}
		p.Windows = nil
		l := p.Linux
		l.normalize()
		if l.Password == "" && p.ID != "" {
			if old, ok := m.Get(p.ID); ok && old.Linux != nil {
				l.PasswordHash = old.Linux.PasswordHash
			}
		}
		if err := l.Validate(); err != nil {
			return err
		}
		if l.Password != "" {
			l.PasswordHash = HashPassword(l.Password)
			l.Password = ""
		}
		return nil
	}
	return verr("kind", "must be windows or linux")
}

// Save creates (empty ID) or replaces a profile.
func (m *Manager) Save(p Profile) (Profile, error) {
	if err := m.Prepare(&p); err != nil {
		return Profile{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if p.ID == "" {
		if len(m.list) >= 200 {
			return Profile{}, verr("", "at most 200 profiles")
		}
		p.ID = newID()
		m.list = append(m.list, p)
	} else {
		found := false
		for i := range m.list {
			if m.list[i].ID == p.ID {
				if m.list[i].Kind != p.Kind {
					return Profile{}, verr("kind", "the kind of a profile cannot change")
				}
				m.list[i], found = p, true
			}
		}
		if !found {
			return Profile{}, os.ErrNotExist
		}
	}
	if err := m.st.PutJSON(storeKey, m.list); err != nil {
		return Profile{}, err
	}
	return p, nil
}

func (m *Manager) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.list {
		if m.list[i].ID == id {
			m.list = append(m.list[:i], m.list[i+1:]...)
			return m.st.PutJSON(storeKey, m.list)
		}
	}
	return os.ErrNotExist
}

const randChars = "abcdefghijkmnpqrstuvwxyz23456789"

// RandomSuffix is used for computer and host names (no per-host config).
func RandomSuffix(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	for i := range b {
		b[i] = randChars[int(b[i])%len(randChars)]
	}
	return string(b)
}

var (
	hashRe  = regexp.MustCompile(`^\$[0-9a-z]{1,3}\$[./A-Za-z0-9$=]{8,200}$`)
	refIDRe = regexp.MustCompile(`^[0-9a-f]{8}$`)
)

// CheckImport validates profiles from a backup without storing them and
// returns them prepared (Linux passwords hashed).
func (m *Manager) CheckImport(in []Profile) ([]Profile, error) {
	if len(in) > 200 {
		return nil, verr("profiles", "at most 200 profiles")
	}
	out := make([]Profile, 0, len(in))
	for i, p := range in {
		if p.Linux != nil {
			l := *p.Linux
			p.Linux = &l
			if l.Password == "" && l.PasswordHash != "" && !hashRe.MatchString(l.PasswordHash) {
				return nil, verr(fmt.Sprintf("profiles.%d.linux.passwordHash", i), "not a password hash")
			}
		}
		if p.Windows != nil {
			w := *p.Windows
			p.Windows = &w
		}
		keepID := p.ID
		if !refIDRe.MatchString(keepID) {
			keepID = ""
		}
		p.ID = "" // Prepare must not take the password hash of a profile here
		if err := m.Prepare(&p); err != nil {
			if ve, ok := err.(*ValidationError); ok {
				return nil, verr(fmt.Sprintf("profiles.%d (%s).%s", i, p.Name, ve.Field), "%s", ve.Msg)
			}
			return nil, err
		}
		p.ID = keepID
		out = append(out, p)
	}
	return out, nil
}

// Import adds or replaces profiles from a backup. A profile keeps its ID
// unless a profile of another kind has it here; then it gets a new one.
// The result maps backup IDs to the IDs used here. Nothing is stored when
// one profile is invalid.
func (m *Manager) Import(in []Profile) (map[string]string, error) {
	prepared, err := m.CheckImport(in)
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := map[string]string{}
	next := append([]Profile{}, m.list...)
	for _, p := range prepared {
		orig := p.ID
		idx := -1
		for i := range next {
			if p.ID != "" && next[i].ID == p.ID {
				idx = i
			}
		}
		if idx >= 0 && next[idx].Kind != p.Kind {
			idx, p.ID = -1, ""
		}
		if p.ID == "" {
			p.ID = newID()
		}
		if idx >= 0 {
			next[idx] = p
		} else {
			if len(next) >= 200 {
				return nil, verr("profiles", "at most 200 profiles")
			}
			next = append(next, p)
		}
		if orig != "" {
			ids[orig] = p.ID
		}
	}
	if err := m.st.PutJSON(storeKey, next); err != nil {
		return nil, err
	}
	m.list = next
	return ids, nil
}
