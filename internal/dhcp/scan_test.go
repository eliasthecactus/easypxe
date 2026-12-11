package dhcp

import (
	"net"
	"testing"

	"github.com/insomniacslk/dhcp/dhcpv4"
)

func mkOffer(t *testing.T, mods ...dhcpv4.Modifier) *dhcpv4.DHCPv4 {
	t.Helper()
	m, err := dhcpv4.New(append([]dhcpv4.Modifier{dhcpv4.WithMessageType(dhcpv4.MessageTypeOffer)}, mods...)...)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestMergeOffer(t *testing.T) {
	// a plain DHCP server: address, siaddr set to itself, no boot file
	f := &Found{ID: "10.0.0.1"}
	mergeOffer(f, mkOffer(t, dhcpv4.WithYourIP(net.IPv4(10, 0, 0, 50)), dhcpv4.WithServerIP(net.IPv4(10, 0, 0, 1))))
	if !f.Address || f.Offer != "10.0.0.50" || f.Boot {
		t.Errorf("plain server: %+v", f)
	}
	// the same server answering the PXE probe with options 66/67
	mergeOffer(f, mkOffer(t, dhcpv4.WithYourIP(net.IPv4(10, 0, 0, 50)),
		dhcpv4.WithOption(dhcpv4.OptBootFileName("pxelinux.0")), dhcpv4.WithOption(dhcpv4.OptTFTPServerName("10.0.0.9"))))
	if !f.Boot || f.BootFile != "pxelinux.0" || f.NextServer != "10.0.0.9" {
		t.Errorf("dhcp with boot options: %+v", f)
	}
	// a proxyDHCP server: no address, PXEClient class
	p := &Found{ID: "10.0.0.7"}
	mergeOffer(p, mkOffer(t, dhcpv4.WithOption(dhcpv4.OptClassIdentifier("PXEClient")), dhcpv4.WithServerIP(net.IPv4(10, 0, 0, 7))))
	if p.Address || !p.Boot || p.NextServer != "10.0.0.7" {
		t.Errorf("proxyDHCP: %+v", p)
	}
}

func TestOthers(t *testing.T) {
	r := ScanResult{Servers: []Found{{ID: "10.0.0.1"}, {ID: "10.0.0.2"}}}
	if o := r.Others(net.ParseIP("10.0.0.2")); len(o) != 1 || o[0].ID != "10.0.0.1" {
		t.Errorf("%+v", o)
	}
}
