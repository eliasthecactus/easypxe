// pxeprobe acts like a PXE client to test an easypxe instance over a real
// network: DHCP discover (and request), TFTP download of the boot file and
// HTTP download of the menu. Linux only; run it in a container on the same
// network as easypxe.
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/insomniacslk/dhcp/dhcpv4"
	"github.com/insomniacslk/dhcp/iana"
	"github.com/pin/tftp/v3"
)

var (
	flagIface  = flag.String("iface", "eth0", "interface")
	flagArch   = flag.Int("arch", 7, "client arch (option 93): 0 BIOS, 7 UEFI x64, 11 ARM64, 16 UEFI HTTP")
	flagIPXE   = flag.Bool("ipxe", false, "send user class iPXE")
	flagPlain  = flag.Bool("plain", false, "no PXE vendor class (a normal DHCP client)")
	flagExpect = flag.String("expect", "", "expected boot file (\"-\" = expect no answer)")
	flagFull   = flag.Bool("full", false, "full DHCP: expect an address and do the REQUEST/ACK")
	flagFetch  = flag.Bool("fetch", false, "download the boot file (TFTP or HTTP)")
	flag4011   = flag.Bool("pxe4011", false, "after the offer, send a PXE REQUEST to port 4011 (proxy mode)")
)

func fail(format string, args ...any) {
	fmt.Printf("FAIL: "+format+"\n", args...)
	os.Exit(1)
}

func listen(port int) net.PacketConn {
	lc := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
		var serr error
		c.Control(func(fd uintptr) {
			serr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_BROADCAST, 1)
			if serr == nil {
				serr = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1)
			}
		})
		return serr
	}}
	c, err := lc.ListenPacket(context.Background(), "udp4", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil {
		fail("listen :%d: %v", port, err)
	}
	return c
}

func mods() []dhcpv4.Modifier {
	var m []dhcpv4.Modifier
	if !*flagPlain {
		vc := fmt.Sprintf("PXEClient:Arch:%05d:UNDI:003016", *flagArch)
		if *flagArch == 16 || *flagArch == 19 {
			vc = fmt.Sprintf("HTTPClient:Arch:%05d:UNDI:003001", *flagArch)
		}
		m = append(m, dhcpv4.WithOption(dhcpv4.OptClassIdentifier(vc)),
			dhcpv4.WithOption(dhcpv4.OptClientArch(iana.Arch(*flagArch))))
	}
	if *flagIPXE {
		m = append(m, dhcpv4.WithUserClass("iPXE", false))
	}
	return m
}

func waitReply(c net.PacketConn, xid dhcpv4.TransactionID, mt dhcpv4.MessageType, d time.Duration) *dhcpv4.DHCPv4 {
	c.SetReadDeadline(time.Now().Add(d))
	buf := make([]byte, 2048)
	for {
		n, _, err := c.ReadFrom(buf)
		if err != nil {
			return nil
		}
		m, err := dhcpv4.FromBytes(buf[:n])
		if err != nil || m.TransactionID != xid || m.OpCode != dhcpv4.OpcodeBootReply {
			continue
		}
		if m.MessageType() == mt || (mt == dhcpv4.MessageTypeAck && m.MessageType() == dhcpv4.MessageTypeNak) {
			return m
		}
	}
}

func main() {
	flag.Parse()
	ifi, err := net.InterfaceByName(*flagIface)
	if err != nil {
		fail("%v", err)
	}
	c := listen(68)
	defer c.Close()
	disc, _ := dhcpv4.NewDiscovery(ifi.HardwareAddr, mods()...)
	if _, err := c.WriteTo(disc.ToBytes(), &net.UDPAddr{IP: net.IPv4bcast, Port: 67}); err != nil {
		fail("send discover: %v", err)
	}
	offer := waitReply(c, disc.TransactionID, dhcpv4.MessageTypeOffer, 3*time.Second)
	if *flagExpect == "-" {
		if offer != nil {
			fail("expected no answer, got offer with file %q", offer.BootFileName)
		}
		fmt.Println("OK: no answer, as expected")
		return
	}
	if offer == nil {
		fail("no offer within 3 s")
	}
	fmt.Printf("offer: server=%s yiaddr=%s siaddr=%s file=%q vendor=%q\n",
		offer.ServerIdentifier(), offer.YourIPAddr, offer.ServerIPAddr, offer.BootFileName, offer.ClassIdentifier())
	if *flagExpect != "" && offer.BootFileName != *flagExpect {
		fail("boot file %q, want %q", offer.BootFileName, *flagExpect)
	}
	if *flagFull {
		if offer.YourIPAddr.IsUnspecified() {
			fail("full mode offer without an address")
		}
		req, _ := dhcpv4.NewRequestFromOffer(offer, mods()...)
		c.WriteTo(req.ToBytes(), &net.UDPAddr{IP: net.IPv4bcast, Port: 67})
		ack := waitReply(c, req.TransactionID, dhcpv4.MessageTypeAck, 3*time.Second)
		if ack == nil || ack.MessageType() != dhcpv4.MessageTypeAck {
			fail("no ACK for %s (%v)", offer.YourIPAddr, ack)
		}
		fmt.Printf("ack: %s lease=%s router=%v dns=%v\n", ack.YourIPAddr, ack.IPAddressLeaseTime(0), ack.Router(), ack.DNS())
	} else if !offer.YourIPAddr.IsUnspecified() {
		fail("proxy offer must not contain an address, got %s", offer.YourIPAddr)
	}
	if *flag4011 {
		addrs, _ := ifi.Addrs()
		var me net.IP
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
				me = n.IP.To4()
			}
		}
		req, _ := dhcpv4.NewDiscovery(ifi.HardwareAddr, mods()...)
		req.UpdateOption(dhcpv4.OptMessageType(dhcpv4.MessageTypeRequest))
		req.ClientIPAddr = me
		req.SetUnicast()
		c4 := listen(4011)
		defer c4.Close()
		c4.WriteTo(req.ToBytes(), &net.UDPAddr{IP: offer.ServerIdentifier(), Port: 4011})
		ack := waitReply(c, req.TransactionID, dhcpv4.MessageTypeAck, 2*time.Second)
		if ack == nil {
			ack = waitReply(c4, req.TransactionID, dhcpv4.MessageTypeAck, 1*time.Second)
		}
		if ack == nil {
			fail("no ACK from port 4011")
		}
		fmt.Printf("pxe 4011 ack: file=%q\n", ack.BootFileName)
	}
	if *flagFetch {
		file := offer.BootFileName
		var data []byte
		if strings.HasPrefix(file, "http://") {
			resp, err := http.Get(file)
			if err != nil {
				fail("http: %v", err)
			}
			data, _ = io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != 200 {
				fail("http %s: %s", file, resp.Status)
			}
		} else {
			cl, err := tftp.NewClient(net.JoinHostPort(offer.ServerIPAddr.String(), "69"))
			if err != nil {
				fail("tftp: %v", err)
			}
			cl.SetBlockSize(1468)
			wt, err := cl.Receive(file, "octet")
			if err != nil {
				fail("tftp %s: %v", file, err)
			}
			var b bytes.Buffer
			if _, err := wt.WriteTo(&b); err != nil {
				fail("tftp %s: %v", file, err)
			}
			data = b.Bytes()
		}
		fmt.Printf("fetched %s: %d bytes", file, len(data))
		if bytes.HasPrefix(data, []byte("#!ipxe")) {
			fmt.Printf(", first line %q", strings.SplitN(string(data), "\n", 2)[0])
		} else if len(data) > 2 && data[0] == 'M' && data[1] == 'Z' {
			fmt.Print(", PE/EFI binary")
		}
		fmt.Println()
		if len(data) == 0 {
			fail("empty file")
		}
	}
	fmt.Println("OK")
}
