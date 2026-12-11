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
		out := w.Unattend(WinTarget{UEFI: uefi, EditionIndex: 6, EditionID: "Professional", BootURL: "http://10.0.0.2:8080", ComputerName: w.ComputerName()})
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
	if n := w.ComputerName(); len(n) > 15 {
		t.Fatalf("%s is longer than 15", n)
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
	for _, want := range []string{"url --url=http://s:8080/img/x/", "user --name=localadmin --groups=wheel --iscrypted --password=$6$", "sshkey --username=localadmin", "--xlayouts='ch'", "%post\necho hi > /etc/motd"} {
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
