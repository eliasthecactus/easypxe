package clients

import (
	"testing"
	"time"
)

func TestFlow(t *testing.T) {
	tr := New()
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	tr.now = func() time.Time { return now }
	step := func(d time.Duration) { now = now.Add(d) }

	tr.DHCP("aa:bb:cc:dd:ee:ff", "", "UEFI x64") // proxyDHCP: no IP yet
	step(time.Second)
	tr.Seen("10.0.0.5", StageLoader, "ipxe.efi") // TFTP knows only the IP
	tr.Seen("10.0.0.5", StageMenu, "")
	if l := tr.List(); len(l) != 2 {
		t.Fatalf("want 2 entries before the MAC is known, got %d", len(l))
	}
	step(time.Second)
	tr.Chose("aa:bb:cc:dd:ee:ff", "10.0.0.5", "win11")
	l := tr.List()
	if len(l) != 1 || l[0].IP != "10.0.0.5" || l[0].Stage != StageBooting || l[0].Entry != "win11" || l[0].Firmware != "UEFI x64" {
		t.Fatalf("after merge: %+v", l)
	}
	tr.Seen("10.0.0.5", StageInstalling, "install.cmd")
	tr.DHCP("aa:bb:cc:dd:ee:ff", "", "UEFI x64") // WinPE DHCP: no step back
	if s := tr.List()[0].Stage; s != StageInstalling {
		t.Fatalf("stage went back to %s", s)
	}
	step(20 * time.Minute)
	tr.DHCP("aa:bb:cc:dd:ee:ff", "", "UEFI x64") // reboot during setup: new cycle
	if s := tr.List()[0].Stage; s != StageDHCP {
		t.Fatalf("new boot after a pause should restart, got %s", s)
	}
	tr.Finished("10.0.0.77", "LAB-AB123") // report from a new address
	c := tr.List()[0]
	if c.Host != "LAB-AB123" || c.Installed == nil {
		t.Fatalf("report not linked: %+v", c)
	}
}

func TestFinishedFallback(t *testing.T) {
	tr := New()
	tr.Chose("aa:aa:aa:aa:aa:aa", "10.0.0.9", "ubuntu")
	tr.Seen("10.0.0.9", StageInstalling, "user-data")
	tr.Finished("10.0.0.40", "lab-xyz") // installed system got another IP
	l := tr.List()
	if len(l) != 1 || l[0].Stage != StageFinished || l[0].Host != "lab-xyz" {
		t.Fatalf("%+v", l)
	}
}
