package profiles

import (
	"strings"
	"testing"
)

func TestUnattendIsXML(t *testing.T) {
	w := DefaultWindows()
	w.AdminPassword = `p<a>s&s"`
	w.FirstLogon = []string{`cmd /c echo "a & b" > c:\x.txt`}
	w.ComputerPrefix = "lab"
	if err := w.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, uefi := range []bool{true, false} {
		out := w.Unattend(WinTarget{UEFI: uefi, EditionIndex: 6, EditionID: "Professional", BootURL: "http://10.0.0.2:8080", ComputerName: w.ComputerName("")})
		if err := checkXML(out); err != nil {
			t.Fatalf("uefi=%v: %v\n%s", uefi, err, out)
		}
		for _, want := range []string{"<Value>6</Value>", "W269N-WFGWX-YVC9B-4J6C9-T83GX", "<ComputerName>LAB-", "p&lt;a&gt;s&amp;s", "report?os=windows"} {
			if !strings.Contains(out, want) {
				t.Errorf("uefi=%v: missing %q", uefi, want)
			}
		}
		if uefi != strings.Contains(out, "<Type>EFI</Type>") {
			t.Errorf("uefi=%v: wrong partition layout", uefi)
		}
	}
}

func TestComputerNameLength(t *testing.T) {
	w := &Windows{ComputerPrefix: "abcdefghi"}
	if n := w.ComputerName(""); len(n) > 15 {
		t.Fatalf("%s is longer than 15", n)
	}
	w.NameMode = NameSerial
	for serial, want := range map[string]string{"5CG1234XYZ": "ABCDEFGHI-34XYZ", "": "", "PF-3 A": "ABCDEFGHI-PF3A"} {
		got := w.ComputerName(serial)
		if want == "" {
			if !strings.HasPrefix(got, "ABCDEFGHI-") || len(got) > 15 {
				t.Errorf("no serial: %q", got)
			}
			continue
		}
		if got != want {
			t.Errorf("serial %q: got %q, want %q", serial, got, want)
		}
	}
	w.ComputerPrefix = ""
	if got := w.ComputerName("ABCDEFGHIJKLMNOPQRS"); got != "EFGHIJKLMNOPQRS" {
		t.Errorf("long serial without prefix: %q", got)
	}
}

func TestUnattendOptions(t *testing.T) {
	w := DefaultWindows()
	w.AdminPassword = "pw"
	w.Keyboard = "ch" // profile from before v0.3
	w.RecoveryMB = 1000
	w.RemoteDesktop, w.NoAutoBitLocker, w.LaunchToThisPC, w.TaskbarSearch = true, true, true, "icon"
	w.RemoveApps = []string{"xbox-apps", "onedrive", "wordpad", "recall"}
	w.Wifi = &Wifi{SSID: "Lab <net>", Password: "12345678", Auth: "wpa2"}
	w.ScriptSystem = "Write-Output 'sys & more'"
	w.ScriptFirstLogon = "Write-Output first"
	w.ScriptUser = "Write-Output user"
	w.normalize()
	if err := w.Validate(); err != nil {
		t.Fatal(err)
	}
	if w.Keyboard != "00000807" {
		t.Fatalf("old keyboard id not converted: %q", w.Keyboard)
	}
	for _, uefi := range []bool{true, false} {
		out := w.Unattend(WinTarget{UEFI: uefi, EditionIndex: 1, BootURL: "http://s", ComputerName: "PC"})
		if err := checkXML(out); err != nil {
			t.Fatalf("not XML: %v\n%s", err, out)
		}
		for _, want := range []string{"<InputLocale>0807:00000807</InputLocale>", "<Label>Recovery</Label>",
			`<Extensions xmlns="https://github.com/eliasthecactus/easypxe">`, `C:\Windows\Setup\Scripts\specialize.ps1`,
			"PreventDeviceEncryption", "fDenyTSConnections", "Microsoft.GamingApp", "Microsoft.Windows.WordPad", "Recall",
			"OneDriveSetup", "netsh.exe wlan add profile", "&lt;name&gt;Lab &amp;lt;net&amp;gt;&lt;/name&gt;", "SearchboxTaskbarMode -Type DWord -Value 1",
			"firstlogon.ps1", "RunOnce", "system-custom.ps1", "maxpwage:UNLIMITED"} {
			if !strings.Contains(out, want) {
				t.Errorf("uefi=%v: missing %q", uefi, want)
			}
		}
		if uefi && !strings.Contains(out, "<PartitionID>4</PartitionID></InstallTo>") {
			t.Errorf("UEFI with recovery: Windows must be partition 4\n%s", out)
		}
		if !uefi && !strings.Contains(out, "<TypeID>0x27</TypeID>") {
			t.Error("BIOS recovery partition type")
		}
	}
	if len(extractCmd) > 259 {
		t.Fatalf("extract command is %d characters, RunSynchronous allows 259", len(extractCmd))
	}
}

func TestInstallCmd(t *testing.T) {
	c := InstallCmd{Label: "Win & 11", ServerIP: "10.0.0.2", Share: "easypxe", User: "easypxe", Pass: "pw", ImageID: "abcd1234", Unattend: true, Bypass: true}
	out := c.Render()
	for _, want := range []string{"\r\n", `net use Z: \\10.0.0.2\easypxe /user:easypxe pw`, `Z:\abcd1234\sources\setup.exe /unattend:X:\Windows\System32\easypxe.xml`, "LabConfig", "echo easypxe: Win  11"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
}

func TestLinuxRender(t *testing.T) {
	l := DefaultLinux()
	l.Password = "secret"
	l.SSHKeys = []string{"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIO6WKgtj2DFEADjWrPhtopKfS6e2xRONQjJdur4r58rF me@x"}
	l.Packages = []string{"htop"}
	l.Post = []string{"echo hi > /etc/motd"}
	if err := l.Validate(); err != nil {
		t.Fatal(err)
	}
	l.PasswordHash = HashPassword(l.Password)
	tg := LinuxTarget{BootURL: "http://s:8080", EntryURL: "http://s:8080/l/e", RepoURL: "http://s:8080/img/x/", Hostname: "linux-abcde"}
	ai := l.Autoinstall(tg)
	for _, want := range []string{"#cloud-config", `hostname: "linux-abcde"`, `password: "$6$`, "allow-pw: false", `- "htop"`, "http://s:8080/l/e/post.sh", "report?os=ubuntu"} {
		if !strings.Contains(ai, want) {
			t.Errorf("autoinstall: missing %q in\n%s", want, ai)
		}
	}
	ps := l.Preseed(tg)
	if !strings.Contains(ps, "d-i pkgsel/include string htop") || !strings.Contains(ps, "in-target sh /tmp/easypxe-post.sh") {
		t.Errorf("preseed:\n%s", ps)
	}
	ks := l.Kickstart(tg)
	for _, want := range []string{"url --url=http://s:8080/img/x/", "user --name=localadmin --groups=wheel --iscrypted --password=$6$", "sshkey --username=localadmin", "--xlayouts='ch'", "%post\n", "echo hi > /etc/motd\ncurl", "dnf-automatic"} {
		if !strings.Contains(ks, want) {
			t.Errorf("kickstart: missing %q in\n%s", want, ks)
		}
	}
	if !strings.Contains(l.PostScript("debian"), "authorized_keys") || strings.Contains(l.PostScript("ubuntu"), "authorized_keys") {
		t.Error("ssh keys belong in post.sh only for Debian")
	}
}

func TestReservedNames(t *testing.T) {
	l := DefaultLinux()
	l.Password = "x"
	l.User = "admin"
	if l.Validate() == nil {
		t.Error("admin must be rejected (Debian)")
	}
	w := DefaultWindows()
	w.AdminPassword = "x"
	w.AdminUser = "Administrator"
	if w.Validate() == nil {
		t.Error("Administrator must be rejected")
	}
}

func TestLinuxOptions(t *testing.T) {
	l := DefaultLinux()
	l.Password = "secret"
	l.HostMode, l.HostPrefix, l.Disk, l.Encrypt, l.Passphrase = NameSerial, "lab", "largest", true, "luks-pass-1"
	l.Mirror, l.Proxy, l.NTP, l.Firewall, l.SELinux, l.InstallType = "https://mirror.example.ch/debian/", "http://proxy:3128", []string{"ntp.example.ch"}, true, "permissive", "minimal"
	l.normalize()
	if err := l.Validate(); err != nil {
		t.Fatal(err)
	}
	l.PasswordHash = HashPassword(l.Password)
	tg := LinuxTarget{BootURL: "http://s:8080", EntryURL: "http://s:8080/l/e", RepoURL: "http://s:8080/img/x/", Hostname: "lab-abcde"}
	checks := map[string][]string{
		l.Autoinstall(tg): {"name: lvm", `password: "luks-pass-1"`, "match: {size: largest}", "source: {id: ubuntu-server-minimal}",
			`proxy: "http://proxy:3128"`, `uri: "https://mirror.example.ch/debian/"`, "updates: security", "product_serial"},
		l.Preseed(tg): {"partman-auto/method string crypto", "partman-crypto/passphrase password luks-pass-1", "mirror/protocol string https",
			"mirror/https/hostname string mirror.example.ch", "mirror/https/directory string /debian", "mirror/https/proxy string http://proxy:3128",
			"tasksel/first multiselect ssh-server", "partman/early_command", "update-policy select unattended-upgrades", "pkgsel/include string ufw"},
		l.Kickstart(tg): {"timesource --ntp-server=ntp.example.ch", "firewall --enabled --ssh", "selinux --permissive", "%include /tmp/easypxe-disk.ks",
			"autopart --type=lvm --encrypted --luks-version=luks2 --passphrase=luks-pass-1", "%pre\nd=$(", "product_serial", "proxy=http://proxy:3128"},
		l.PostScript("ubuntu"): {`echo "lab-$sn" > /etc/hostname`, "NTP=ntp.example.ch", "ufw allow 22/tcp"},
	}
	for out, wants := range checks {
		for _, want := range wants {
			if !strings.Contains(out, want) {
				t.Errorf("missing %q in\n%s", want, out)
			}
		}
	}
	// a profile saved before v0.3 keeps its old behavior
	old := &Linux{Locale: "en_US.UTF-8", Keyboard: "ch", TimeZone: "UTC", User: "u", PasswordHash: "$6$x"}
	if ks := old.Kickstart(tg); !strings.Contains(ks, "autopart\n") || !strings.Contains(ks, "@^minimal-environment") {
		t.Errorf("old kickstart:\n%s", ks)
	}
	if ai := old.Autoinstall(tg); !strings.Contains(ai, "name: direct") {
		t.Errorf("old autoinstall:\n%s", ai)
	}
	bad := DefaultLinux()
	bad.Password, bad.Encrypt, bad.Passphrase = "x", true, "short"
	if err := bad.Validate(); err == nil {
		t.Error("short passphrase accepted")
	}
}
