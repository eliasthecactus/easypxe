// Package dhcp answers network boot clients, either as a proxyDHCP server
// next to the existing DHCP server or as the only DHCP server (full mode).
package dhcp

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/insomniacslk/dhcp/dhcpv4"
	"github.com/insomniacslk/dhcp/iana"

	"github.com/eliasthecactus/easypxe/internal/settings"
)

func itoa(i int) string { return strconv.Itoa(i) }

// Config is what the service needs from the settings, resolved.
type Config struct {
	Mode       string
	Iface      string
	ServerIP   net.IP
	BootPort   int
	EFILoader  string
	SecureBoot bool
	Full       settings.FullDHCP
	OwnMAC     string // requests from this address (our own network scan) are ignored
}

// client describes a DHCP request from a boot client's point of view.
type client struct {
	PXE     bool // vendor class PXEClient
	HTTP    bool // vendor class HTTPClient (UEFI HTTP boot)
	IPXE    bool // iPXE is already running
	Arch    iana.Arch
	HasArch bool
}

func classify(m *dhcpv4.DHCPv4) client {
	var c client
	vc := m.ClassIdentifier()
	c.PXE = strings.HasPrefix(vc, "PXEClient")
	c.HTTP = strings.HasPrefix(vc, "HTTPClient")
	for _, uc := range m.UserClass() {
		if uc == "iPXE" {
			c.IPXE = true
		}
	}
	if m.Options.Has(dhcpv4.GenericOptionCode(175)) { // iPXE encapsulated options
		c.IPXE = true
	}
	if a := m.ClientArch(); len(a) > 0 {
		c.Arch, c.HasArch = a[0], true
	}
	return c
}

func (c client) bootClient() bool { return c.PXE || c.HTTP || c.IPXE }

func (c client) String() string {
	kind := "PXE"
	switch {
	case c.IPXE:
		kind = "iPXE"
	case c.HTTP:
		kind = "UEFI HTTP"
	}
	return kind + " " + ArchName(c.Arch, c.HasArch)
}

// ArchName is a readable name for a DHCP option 93 value.
func ArchName(a iana.Arch, known bool) string {
	if !known {
		return "unknown arch"
	}
	switch a {
	case iana.INTEL_X86PC:
		return "BIOS"
	case iana.EFI_IA32:
		return "UEFI x86"
	case iana.EFI_X86_64, iana.EFI_BC:
		return "UEFI x64"
	case iana.EFI_ARM64:
		return "UEFI ARM64"
	case iana.EFI_X86_64_HTTP:
		return "UEFI x64 HTTP"
	case iana.EFI_ARM64_HTTP:
		return "UEFI ARM64 HTTP"
	}
	return fmt.Sprintf("arch %d", a)
}

// BootURL is the base URL of the boot HTTP server.
func (cfg Config) BootURL() string {
	return fmt.Sprintf("http://%s:%d", cfg.ServerIP, cfg.BootPort)
}

// BootFile returns the file a client should load: a TFTP path, or an HTTP
// URL for iPXE and UEFI HTTP boot. "" means the architecture is unsupported.
func (cfg Config) BootFile(c client) string {
	if c.IPXE {
		return cfg.BootURL() + "/boot.ipxe"
	}
	efi := "ipxe.efi"
	if cfg.EFILoader == settings.LoaderSNPOnly {
		efi = "snponly.efi"
	}
	if cfg.SecureBoot { // signed shim, which loads the signed iPXE next to it
		efi = "sb/" + strings.TrimSuffix(efi, ".efi") + "-shim.efi"
	}
	switch {
	case !c.HasArch || c.Arch == iana.INTEL_X86PC:
		if c.HTTP {
			return ""
		}
		return "undionly.kpxe"
	case c.Arch == iana.EFI_X86_64 || c.Arch == iana.EFI_BC:
		return efi
	case c.Arch == iana.EFI_ARM64:
		return "arm64/" + efi
	case c.Arch == iana.EFI_X86_64_HTTP:
		return cfg.BootURL() + "/" + efi
	case c.Arch == iana.EFI_ARM64_HTTP:
		return cfg.BootURL() + "/arm64/" + efi
	}
	return ""
}

// BootValues are the option 66/67 values for "off" mode, per client type.
func (cfg Config) BootValues() []map[string]string {
	rows := []struct {
		name string
		c    client
	}{
		{"BIOS (option 93 = 0)", client{PXE: true, Arch: iana.INTEL_X86PC, HasArch: true}},
		{"UEFI x64 (option 93 = 7 or 9)", client{PXE: true, Arch: iana.EFI_X86_64, HasArch: true}},
		{"UEFI ARM64 (option 93 = 11)", client{PXE: true, Arch: iana.EFI_ARM64, HasArch: true}},
		{"UEFI HTTP boot x64 (option 93 = 16)", client{HTTP: true, Arch: iana.EFI_X86_64_HTTP, HasArch: true}},
		{"iPXE (user class \"iPXE\")", client{IPXE: true}},
	}
	out := []map[string]string{}
	for _, r := range rows {
		out = append(out, map[string]string{"client": r.name, "nextServer": cfg.ServerIP.String(), "bootFile": cfg.BootFile(r.c)})
	}
	return out
}

func pxeVendorOptions() dhcpv4.Option {
	// PXE sub-option 6 (discovery control) = 8: boot the file from this
	// offer directly, no boot server discovery, no PXE prompt.
	return dhcpv4.OptGeneric(dhcpv4.OptionVendorSpecificInformation, []byte{6, 1, 8, 255})
}

// result is what the responder wants sent, plus a line for the boot log.
type result struct {
	Resp *dhcpv4.DHCPv4
	Log  string
	Warn bool
}

// leaser hands out addresses in full mode.
type leaser interface {
	Offer(mac string, requested net.IP) (net.IP, error)
	Ack(mac string, ip net.IP, hostname string) bool
	Release(mac string)
	Decline(mac string, ip net.IP)
}

type responder struct {
	cfg    Config
	leases leaser
	now    func() time.Time
	// skip, if set, says that a client chose "local disk" a moment ago:
	// its firmware boot requests get no boot file, so the firmware goes on
	// to the disk instead of another round through the network.
	skip func(mac string) bool
}

func (r *responder) skipBoot(req *dhcpv4.DHCPv4, c client) bool {
	return r.skip != nil && !c.IPXE && r.skip(req.ClientHWAddr.String())
}

// respond computes the reply to req received on localPort. A nil result
// means: stay silent.
func (r *responder) respond(req *dhcpv4.DHCPv4, localPort int) *result {
	if req.OpCode != dhcpv4.OpcodeBootRequest {
		return nil
	}
	switch r.cfg.Mode {
	case settings.ModeProxy:
		return r.proxy(req, localPort)
	case settings.ModeFull:
		if localPort != dhcpv4.ServerPort {
			return nil
		}
		return r.full(req)
	}
	return nil
}

func (r *responder) bootFields(resp *dhcpv4.DHCPv4, c client) string {
	file := r.cfg.BootFile(c)
	if file == "" {
		return ""
	}
	resp.ServerIPAddr = r.cfg.ServerIP
	resp.BootFileName = file
	resp.UpdateOption(dhcpv4.OptBootFileName(file))
	resp.UpdateOption(dhcpv4.OptTFTPServerName(r.cfg.ServerIP.String()))
	if c.HTTP {
		resp.UpdateOption(dhcpv4.OptClassIdentifier("HTTPClient"))
	} else if c.PXE {
		resp.UpdateOption(dhcpv4.OptClassIdentifier("PXEClient"))
		if !c.IPXE {
			resp.UpdateOption(pxeVendorOptions())
		}
	}
	return file
}

func (r *responder) proxy(req *dhcpv4.DHCPv4, localPort int) *result {
	c := classify(req)
	if !c.PXE && !c.HTTP {
		return nil // not a boot client: the real DHCP server answers it
	}
	if r.skipBoot(req, c) {
		if req.MessageType() == dhcpv4.MessageTypeDiscover && localPort == dhcpv4.ServerPort {
			return &result{Log: fmt.Sprintf("%s: chose local disk, not answered", c)}
		}
		return nil
	}
	var mt dhcpv4.MessageType
	switch req.MessageType() {
	case dhcpv4.MessageTypeDiscover:
		if localPort != dhcpv4.ServerPort {
			return nil
		}
		mt = dhcpv4.MessageTypeOffer
	case dhcpv4.MessageTypeRequest:
		// A REQUEST on 67 is for the real DHCP server unless it names us.
		sid := req.ServerIdentifier()
		if localPort == dhcpv4.ServerPort && (sid == nil || !sid.Equal(r.cfg.ServerIP)) {
			return nil
		}
		mt = dhcpv4.MessageTypeAck
	default:
		return nil
	}
	resp, err := dhcpv4.NewReplyFromRequest(req,
		dhcpv4.WithMessageType(mt),
		dhcpv4.WithOption(dhcpv4.OptServerIdentifier(r.cfg.ServerIP)),
		dhcpv4.WithOptionCopied(req, dhcpv4.OptionClientMachineIdentifier),
	)
	if err != nil {
		return nil
	}
	resp.YourIPAddr = net.IPv4zero
	file := r.bootFields(resp, c)
	if file == "" {
		return &result{Log: fmt.Sprintf("%s: unsupported architecture, not answered", c), Warn: true}
	}
	return &result{Resp: resp, Log: fmt.Sprintf("%s %s → %s", c, strings.ToLower(mt.String()), file)}
}

func (r *responder) full(req *dhcpv4.DHCPv4) *result {
	mac := req.ClientHWAddr.String()
	if !req.GatewayIPAddr.IsUnspecified() {
		return &result{Log: "request through a DHCP relay ignored (full mode serves the local subnet only)", Warn: true}
	}
	c := classify(req)
	switch req.MessageType() {
	case dhcpv4.MessageTypeDiscover:
		ip, err := r.leases.Offer(mac, req.RequestedIPAddress())
		if err != nil {
			return &result{Log: "no address offered: " + err.Error(), Warn: true}
		}
		return r.fullReply(req, c, dhcpv4.MessageTypeOffer, ip)
	case dhcpv4.MessageTypeRequest:
		if sid := req.ServerIdentifier(); sid != nil && !sid.Equal(r.cfg.ServerIP) {
			r.leases.Release(mac) // the client chose another server
			return nil
		}
		ip := req.RequestedIPAddress()
		if ip == nil || ip.IsUnspecified() {
			ip = req.ClientIPAddr // renewing
		}
		if ip == nil || ip.IsUnspecified() || !r.leases.Ack(mac, ip, req.HostName()) {
			nak, err := dhcpv4.NewReplyFromRequest(req,
				dhcpv4.WithMessageType(dhcpv4.MessageTypeNak),
				dhcpv4.WithOption(dhcpv4.OptServerIdentifier(r.cfg.ServerIP)),
			)
			if err != nil {
				return nil
			}
			nak.YourIPAddr = net.IPv4zero
			nak.SetBroadcast()
			return &result{Resp: nak, Log: fmt.Sprintf("nak %s (not available for this client)", ip), Warn: true}
		}
		return r.fullReply(req, c, dhcpv4.MessageTypeAck, ip)
	case dhcpv4.MessageTypeRelease:
		r.leases.Release(mac)
		return &result{Log: "released " + req.ClientIPAddr.String()}
	case dhcpv4.MessageTypeDecline:
		r.leases.Decline(mac, req.RequestedIPAddress())
		return &result{Log: fmt.Sprintf("client declined %s (address in use?)", req.RequestedIPAddress()), Warn: true}
	}
	return nil
}

func (r *responder) fullReply(req *dhcpv4.DHCPv4, c client, mt dhcpv4.MessageType, ip net.IP) *result {
	f := r.cfg.Full
	mods := []dhcpv4.Modifier{
		dhcpv4.WithMessageType(mt),
		dhcpv4.WithYourIP(ip),
		dhcpv4.WithNetmask(net.IPMask(net.ParseIP(f.Netmask).To4())),
		dhcpv4.WithLeaseTime(uint32(f.LeaseMinutes * 60)),
		dhcpv4.WithOption(dhcpv4.OptServerIdentifier(r.cfg.ServerIP)),
	}
	if f.Gateway != "" {
		mods = append(mods, dhcpv4.WithOption(dhcpv4.OptRouter(net.ParseIP(f.Gateway).To4())))
	}
	if len(f.DNS) > 0 {
		var ds []net.IP
		for _, d := range f.DNS {
			ds = append(ds, net.ParseIP(d).To4())
		}
		mods = append(mods, dhcpv4.WithOption(dhcpv4.OptDNS(ds...)))
	}
	if f.Domain != "" {
		mods = append(mods, dhcpv4.WithOption(dhcpv4.OptDomainName(f.Domain)))
	}
	resp, err := dhcpv4.NewReplyFromRequest(req, mods...)
	if err != nil {
		return nil
	}
	line := fmt.Sprintf("%s %s", strings.ToLower(mt.String()), ip)
	if c.bootClient() && r.skipBoot(req, c) {
		line = fmt.Sprintf("%s %s (chose local disk: no boot file)", c, line)
	} else if c.bootClient() {
		if file := r.bootFields(resp, c); file != "" {
			line = fmt.Sprintf("%s %s → %s", c, line, file)
		}
	}
	return &result{Resp: resp, Log: line}
}

// destination is where a reply to req must be sent (RFC 2131 4.1).
func destination(req, resp *dhcpv4.DHCPv4, peer *net.UDPAddr) *net.UDPAddr {
	if !req.GatewayIPAddr.IsUnspecified() {
		return &net.UDPAddr{IP: req.GatewayIPAddr, Port: dhcpv4.ServerPort}
	}
	if resp.MessageType() != dhcpv4.MessageTypeNak && !req.ClientIPAddr.IsUnspecified() {
		return &net.UDPAddr{IP: req.ClientIPAddr, Port: dhcpv4.ClientPort}
	}
	// PXE REQUEST to 4011 comes from a configured client: answer it directly.
	if peer != nil && !peer.IP.IsUnspecified() && !peer.IP.Equal(net.IPv4bcast) && peer.Port != dhcpv4.ClientPort {
		return peer
	}
	return &net.UDPAddr{IP: net.IPv4bcast, Port: dhcpv4.ClientPort}
}
