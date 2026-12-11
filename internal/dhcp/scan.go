package dhcp

import (
	"crypto/rand"
	"fmt"
	"net"
	"sort"
	"strings"
	"time"

	"github.com/insomniacslk/dhcp/dhcpv4"
	"github.com/insomniacslk/dhcp/iana"
)

// Found is a DHCP or boot server that answered the network scan.
type Found struct {
	ID         string `json:"id"`                   // server identifier, else source address
	Address    bool   `json:"address"`              // offers IP addresses (a normal DHCP server)
	Offer      string `json:"offer,omitempty"`      // the address it offered
	Boot       bool   `json:"boot"`                 // answers network boot clients
	BootFile   string `json:"bootFile,omitempty"`   // what it tells boot clients to load
	NextServer string `json:"nextServer,omitempty"` // where from (siaddr or option 66)
}

// ScanResult is what one network scan saw.
type ScanResult struct {
	Time    time.Time `json:"time"`
	Iface   string    `json:"iface"`
	Servers []Found   `json:"servers"`
	Error   string    `json:"error,omitempty"`
}

// Others are the servers that are not this easypxe (own = our server IP).
func (r ScanResult) Others(own net.IP) []Found {
	var out []Found
	for _, f := range r.Servers {
		if own == nil || f.ID != own.String() {
			out = append(out, f)
		}
	}
	return out
}

// Scan sends two DHCPDISCOVERs on iface, a plain one and one that looks like
// a BIOS PXE client, and collects the offers for wait. mac is the interface's
// own address (DHCP snooping on switches drops discovers with a foreign one);
// easypxe's own responder ignores requests from it.
func Scan(iface string, mac net.HardwareAddr, wait time.Duration) ScanResult {
	res := ScanResult{Time: time.Now(), Iface: iface, Servers: []Found{}}
	if len(mac) != 6 {
		res.Error = "interface has no Ethernet address"
		return res
	}
	conn, err := listenProbe(iface)
	if err != nil {
		res.Error = fmt.Sprintf("cannot listen on UDP 68: %v", err)
		return res
	}
	defer conn.Close()

	plainXID, pxeXID := randXID(), randXID()
	plain, err := dhcpv4.NewDiscovery(mac, dhcpv4.WithTransactionID(plainXID), dhcpv4.WithBroadcast(true))
	if err != nil {
		res.Error = err.Error()
		return res
	}
	pxe, err := dhcpv4.NewDiscovery(mac, dhcpv4.WithTransactionID(pxeXID), dhcpv4.WithBroadcast(true),
		dhcpv4.WithOption(dhcpv4.OptClassIdentifier("PXEClient:Arch:00000:UNDI:002001")),
		dhcpv4.WithOption(dhcpv4.OptClientArch(iana.INTEL_X86PC)),
		dhcpv4.WithOption(dhcpv4.OptGeneric(dhcpv4.OptionClientNetworkInterfaceIdentifier, []byte{1, 2, 1})),
	)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	dst := &net.UDPAddr{IP: net.IPv4bcast, Port: dhcpv4.ServerPort}
	send := func() error {
		for _, m := range []*dhcpv4.DHCPv4{plain, pxe} {
			if _, err := conn.WriteTo(m.ToBytes(), dst); err != nil {
				return fmt.Errorf("cannot send on %s: %v", iface, err)
			}
		}
		return nil
	}
	if err := send(); err != nil {
		res.Error = err.Error()
		return res
	}

	// Servers may answer late or only to a repeated discover (dnsmasq and
	// ISC dhcpd first ping the address they want to offer), so repeat the
	// discovers like a real client does.
	byID := map[string]*Found{}
	start := time.Now()
	deadline := start.Add(wait)
	resend := []time.Time{start.Add(wait / 3), start.Add(2 * wait / 3)}
	buf := make([]byte, 4096)
	for {
		until := deadline
		if len(resend) > 0 && resend[0].Before(until) {
			until = resend[0]
		}
		_ = conn.SetReadDeadline(until)
		n, from, err := conn.ReadFrom(buf)
		if err != nil {
			if ne, ok := err.(net.Error); !ok || !ne.Timeout() {
				break
			}
			if len(resend) == 0 || !time.Now().Before(deadline) {
				break
			}
			resend = resend[1:]
			_ = send()
			continue
		}
		m, err := dhcpv4.FromBytes(buf[:n])
		if err != nil || m.OpCode != dhcpv4.OpcodeBootReply || m.MessageType() != dhcpv4.MessageTypeOffer {
			continue
		}
		if m.TransactionID != plainXID && m.TransactionID != pxeXID {
			continue
		}
		id := ""
		if sid := m.ServerIdentifier(); sid != nil {
			id = sid.String()
		} else if u, ok := from.(*net.UDPAddr); ok {
			id = u.IP.String()
		}
		f := byID[id]
		if f == nil {
			f = &Found{ID: id}
			byID[id] = f
		}
		mergeOffer(f, m)
	}
	for _, f := range byID {
		res.Servers = append(res.Servers, *f)
	}
	sort.Slice(res.Servers, func(i, j int) bool { return res.Servers[i].ID < res.Servers[j].ID })
	return res
}

// mergeOffer adds what one offer says about its server to f.
func mergeOffer(f *Found, m *dhcpv4.DHCPv4) {
	if m.YourIPAddr != nil && !m.YourIPAddr.IsUnspecified() {
		f.Address = true
		f.Offer = m.YourIPAddr.String()
	}
	file := strings.TrimRight(m.BootFileName, "\x00")
	if o := m.BootFileNameOption(); o != "" {
		file = o
	}
	next := ""
	if o := m.TFTPServerName(); o != "" {
		next = o
	} else if m.ServerIPAddr != nil && !m.ServerIPAddr.IsUnspecified() {
		next = m.ServerIPAddr.String()
	}
	if file != "" || strings.HasPrefix(m.ClassIdentifier(), "PXEClient") {
		f.Boot = true
		if file != "" {
			f.BootFile = file
		}
		if next != "" {
			f.NextServer = next
		}
	}
}

func randXID() dhcpv4.TransactionID {
	var x dhcpv4.TransactionID
	_, _ = rand.Read(x[:])
	return x
}
