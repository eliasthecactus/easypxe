package images

import "testing"

func TestDetect(t *testing.T) {
	cases := []struct {
		paths []string
		kind  string
		keep  bool
	}{
		{[]string{"sources/boot.wim", "sources/install.wim", "boot/bcd"}, KindWindows, false},
		{[]string{"Sources/Boot.wim", "sources/INSTALL.ESD"}, KindWindows, false},
		{[]string{"casper/vmlinuz", "casper/initrd", ".disk/info"}, KindUbuntu, true},
		{[]string{"images/pxeboot/vmlinuz", "images/pxeboot/initrd.img", ".treeinfo", "BaseOS/repodata/repomd.xml"}, KindRHEL, false},
		{[]string{"install.amd/vmlinuz", "install.amd/initrd.gz"}, KindISO, true},
		{[]string{"live/vmlinuz"}, KindISO, true},
		{[]string{"live/vmlinuz", "live/initrd.img", "live/filesystem.squashfs"}, KindLive, false},
	}
	for _, c := range cases {
		d := detect(c.paths)
		if d.kind != c.kind || d.keepISO != c.keep {
			t.Errorf("%v: got %s keep=%v", c.paths, d.kind, d.keepISO)
		}
	}
	d := detect([]string{"live/vmlinuz-6.1.0-37-amd64", "live/initrd.img-6.1.0-37-amd64", "live/filesystem.squashfs", "install.amd/vmlinuz"})
	if d.kind != KindLive || d.kernel != "live/vmlinuz-6.1.0-37-amd64" || d.initrd != "live/initrd.img-6.1.0-37-amd64" {
		t.Errorf("Debian Live: got %+v", d)
	}
	d = detect([]string{"Live/VMLINUZ", "live/vmlinuz1-686", "live/initrd.img", "live/filesystem.squashfs"})
	if d.kernel != "live/vmlinuz" || d.initrd != "live/initrd.img" {
		t.Errorf("GParted: got %+v", d)
	}
	if d := detect([]string{"images/pxeboot/vmlinuz", "images/pxeboot/initrd.img"}); d.note == "" {
		t.Error("netinstall ISO without repo should get a note")
	}
}
