package dhcp

import (
	"net"
	"testing"
	"time"

	"github.com/insomniacslk/dhcp/dhcpv4"
	"github.com/insomniacslk/dhcp/iana"

	"github.com/eliasthecactus/easypxe/internal/settings"
)

var (
	srvIP = net.IPv4(10, 77, 0, 2).To4()
	mac1  = net.HardwareAddr{0xbc, 0x24, 0x11, 0, 0, 1}
	mac2  = net.HardwareAddr{0xbc, 0x24, 0x11, 0, 0, 2}
)

func discover(t *testing.T, mac net.HardwareAddr, mods ...dhcpv4.Modifier) *dhcpv4.DHCPv4 {
	t.Helper()
	d, err := dhcpv4.NewDiscovery(mac, mods...)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func pxe(arch iana.Arch) []dhcpv4.Modifier {
	return []dhcpv4.Modifier{
		dhcpv4.WithOption(dhcpv4.OptClassIdentifier("PXEClient:Arch:00007:UNDI:003016")),
		dhcpv4.WithOption(dhcpv4.OptClientArch(arch)),
	}
}

func proxyResponder() *responder {
	return &responder{cfg: Config{Mode: settings.ModeProxy, ServerIP: srvIP, BootPort: 8080, EFILoader: settings.LoaderIPXE}, now: time.Now}
}

func TestProxyIgnoresNonPXE(t *testing.T) {
	r := proxyResponder()
	if res := r.respond(discover(t, mac1), 67); res != nil {
		t.Fatalf("answered a normal DHCP client: %+v", res)
	}
}

func TestProxyBootFiles(t *testing.T) {
	r := proxyResponder()
	cases := []struct {
		name string
		mods []dhcpv4.Modifier
		want string
	}{
		{"bios", pxe(iana.INTEL_X86PC), "undionly.kpxe"},
		{"uefi x64 (7)", pxe(iana.EFI_X86_64), "ipxe.efi"},
		{"uefi x64 (9)", pxe(iana.EFI_BC), "ipxe.efi"},
		{"uefi arm64", pxe(iana.EFI_ARM64), "arm64/ipxe.efi"},
		{"ipxe", append(pxe(iana.EFI_X86_64), dhcpv4.WithUserClass("iPXE", false)), "http://10.77.0.2:8080/boot.ipxe"},
		{"uefi http", []dhcpv4.Modifier{
			dhcpv4.WithOption(dhcpv4.OptClassIdentifier("HTTPClient:Arch:00016:UNDI:003001")),
			dhcpv4.WithOption(dhcpv4.OptClientArch(iana.EFI_X86_64_HTTP)),
		}, "http://10.77.0.2:8080/ipxe.efi"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := r.respond(discover(t, mac1, c.mods...), 67)
			if res == nil || res.Resp == nil {
				t.Fatal("no reply")
			}
			o := res.Resp
			if o.MessageType() != dhcpv4.MessageTypeOffer {
				t.Fatalf("type %s", o.MessageType())
			}
			if o.BootFileName != c.want || o.BootFileNameOption() != c.want {
				t.Fatalf("boot file %q / %q, want %q", o.BootFileName, o.BootFileNameOption(), c.want)
			}
			if !o.YourIPAddr.IsUnspecified() {
				t.Fatalf("proxy must not offer an address, got %s", o.YourIPAddr)
			}
			if !o.ServerIPAddr.Equal(srvIP) || !o.ServerIdentifier().Equal(srvIP) {
				t.Fatalf("server ip %s id %s", o.ServerIPAddr, o.ServerIdentifier())
			}
		})
	}
}

func TestSNPOnlyLoader(t *testing.T) {
	r := proxyResponder()
	r.cfg.EFILoader = settings.LoaderSNPOnly
	res := r.respond(discover(t, mac1, pxe(iana.EFI_X86_64)...), 67)
	if res.Resp.BootFileName != "snponly.efi" {
		t.Fatalf("got %q", res.Resp.BootFileName)
	}
}

func TestProxyRequestOn4011(t *testing.T) {
	r := proxyResponder()
	req, _ := dhcpv4.NewDiscovery(mac1, pxe(iana.EFI_X86_64)...)
	req.UpdateOption(dhcpv4.OptMessageType(dhcpv4.MessageTypeRequest))
	if res := r.respond(req, 67); res != nil {
		t.Fatal("REQUEST on 67 without our server id must be left to the real DHCP server")
	}
	res := r.respond(req, 4011)
	if res == nil || res.Resp.MessageType() != dhcpv4.MessageTypeAck {
		t.Fatal("expected ACK on 4011")
	}
}

func fullResponder(t *testing.T) *responder {
	f := settings.FullDHCP{RangeStart: "10.77.0.100", RangeEnd: "10.77.0.101", Netmask: "255.255.255.0", Gateway: "10.77.0.1", DNS: []string{"1.1.1.1"}, LeaseMinutes: 60}
	p, err := newPool(net.ParseIP(f.RangeStart), net.ParseIP(f.RangeEnd), []net.IP{srvIP}, time.Hour, nil)
	if err != nil {
		t.Fatal(err)
	}
	return &responder{cfg: Config{Mode: settings.ModeFull, ServerIP: srvIP, BootPort: 8080, EFILoader: settings.LoaderIPXE, Full: f}, leases: p, now: time.Now}
}

func request(t *testing.T, offer *dhcpv4.DHCPv4) *dhcpv4.DHCPv4 {
	t.Helper()
	req, err := dhcpv4.NewRequestFromOffer(offer)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func TestFullDORA(t *testing.T) {
	r := fullResponder(t)
	res := r.respond(discover(t, mac1, pxe(iana.EFI_X86_64)...), 67)
	o := res.Resp
	if o.MessageType() != dhcpv4.MessageTypeOffer || !o.YourIPAddr.Equal(net.ParseIP("10.77.0.100")) {
		t.Fatalf("offer %s %s", o.MessageType(), o.YourIPAddr)
	}
	if o.BootFileName != "ipxe.efi" || len(o.Router()) != 1 || len(o.DNS()) != 1 {
		t.Fatalf("missing options: file %q router %v dns %v", o.BootFileName, o.Router(), o.DNS())
	}
	ack := r.respond(request(t, o), 67).Resp
	if ack.MessageType() != dhcpv4.MessageTypeAck || !ack.YourIPAddr.Equal(o.YourIPAddr) {
		t.Fatalf("ack %s %s", ack.MessageType(), ack.YourIPAddr)
	}
	// Same client again gets the same address.
	o2 := r.respond(discover(t, mac1), 67).Resp
	if !o2.YourIPAddr.Equal(o.YourIPAddr) {
		t.Fatalf("lease not sticky: %s", o2.YourIPAddr)
	}
	// Second client gets the other address, third finds the pool full.
	o3 := r.respond(discover(t, mac2), 67).Resp
	if !o3.YourIPAddr.Equal(net.ParseIP("10.77.0.101")) {
		t.Fatalf("second client got %s", o3.YourIPAddr)
	}
	res4 := r.respond(discover(t, net.HardwareAddr{1, 2, 3, 4, 5, 6}), 67)
	if res4 == nil || res4.Resp != nil || !res4.Warn {
		t.Fatalf("expected pool exhausted warning, got %+v", res4)
	}
}

func TestFullNakForeignAddress(t *testing.T) {
	r := fullResponder(t)
	o := r.respond(discover(t, mac1), 67).Resp
	r.respond(request(t, o), 67)
	// mac2 asks for mac1's address.
	d := discover(t, mac2)
	o2 := r.respond(d, 67).Resp
	req := request(t, o2)
	req.UpdateOption(dhcpv4.OptRequestedIPAddress(o.YourIPAddr))
	res := r.respond(req, 67)
	if res.Resp.MessageType() != dhcpv4.MessageTypeNak {
		t.Fatalf("expected NAK, got %s", res.Resp.MessageType())
	}
}

func TestFullIgnoresOtherServer(t *testing.T) {
	r := fullResponder(t)
	o := r.respond(discover(t, mac1), 67).Resp
	req := request(t, o)
	req.UpdateOption(dhcpv4.OptServerIdentifier(net.IPv4(10, 77, 0, 1)))
	if res := r.respond(req, 67); res != nil {
		t.Fatalf("answered a REQUEST for another server")
	}
}

func TestDestination(t *testing.T) {
	d, _ := dhcpv4.NewDiscovery(mac1)
	resp, _ := dhcpv4.NewReplyFromRequest(d, dhcpv4.WithMessageType(dhcpv4.MessageTypeOffer))
	if got := destination(d, resp, &net.UDPAddr{IP: net.IPv4bcast, Port: 68}); !got.IP.Equal(net.IPv4bcast) || got.Port != 68 {
		t.Fatalf("broadcast expected, got %s", got)
	}
	d.ClientIPAddr = net.IPv4(10, 0, 0, 5)
	if got := destination(d, resp, nil); !got.IP.Equal(d.ClientIPAddr) {
		t.Fatalf("unicast to ciaddr expected, got %s", got)
	}
	d.GatewayIPAddr = net.IPv4(10, 0, 0, 1)
	if got := destination(d, resp, nil); !got.IP.Equal(d.GatewayIPAddr) || got.Port != 67 {
		t.Fatalf("relay expected, got %s", got)
	}
}

func TestSkipAfterLocalDisk(t *testing.T) {
	r := proxyResponder()
	r.skip = func(mac string) bool { return mac == mac1.String() }
	httpBoot := []dhcpv4.Modifier{
		dhcpv4.WithOption(dhcpv4.OptClassIdentifier("HTTPClient:Arch:00016:UNDI:003001")),
		dhcpv4.WithOption(dhcpv4.OptClientArch(iana.EFI_X86_64_HTTP)),
	}
	if res := r.respond(discover(t, mac1, httpBoot...), 67); res == nil || res.Resp != nil {
		t.Fatalf("firmware request after 'local' should only be logged: %+v", res)
	}
	if res := r.respond(discover(t, mac2, httpBoot...), 67); res == nil || res.Resp == nil {
		t.Fatal("another client must still be answered")
	}
	ipxe := append(pxe(iana.EFI_X86_64), dhcpv4.WithUserClass("iPXE", false))
	if res := r.respond(discover(t, mac1, ipxe...), 67); res == nil || res.Resp == nil {
		t.Fatal("iPXE itself must still be answered")
	}
}

func TestSecureBootLoaders(t *testing.T) {
	r := proxyResponder()
	r.cfg.SecureBoot = true
	cases := []struct {
		mods []dhcpv4.Modifier
		want string
	}{
		{pxe(iana.INTEL_X86PC), "undionly.kpxe"},
		{pxe(iana.EFI_X86_64), "sb/ipxe-shim.efi"},
		{pxe(iana.EFI_ARM64), "arm64/sb/ipxe-shim.efi"},
		{[]dhcpv4.Modifier{
			dhcpv4.WithOption(dhcpv4.OptClassIdentifier("HTTPClient:Arch:00016:UNDI:003001")),
			dhcpv4.WithOption(dhcpv4.OptClientArch(iana.EFI_X86_64_HTTP)),
		}, "http://10.77.0.2:8080/sb/ipxe-shim.efi"},
	}
	for _, c := range cases {
		res := r.respond(discover(t, mac1, c.mods...), 67)
		if res == nil || res.Resp == nil || res.Resp.BootFileName != c.want {
			t.Fatalf("want %s, got %+v", c.want, res)
		}
	}
	r.cfg.EFILoader = settings.LoaderSNPOnly
	if res := r.respond(discover(t, mac1, pxe(iana.EFI_X86_64)...), 67); res.Resp.BootFileName != "sb/snponly-shim.efi" {
		t.Fatalf("snponly: %s", res.Resp.BootFileName)
	}
}
