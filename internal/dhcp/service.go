package dhcp

import (
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/insomniacslk/dhcp/dhcpv4"

	"github.com/eliasthecactus/easypxe/internal/clients"
	"github.com/eliasthecactus/easypxe/internal/events"
	"github.com/eliasthecactus/easypxe/internal/portcheck"
	"github.com/eliasthecactus/easypxe/internal/settings"
	"github.com/eliasthecactus/easypxe/internal/store"
)

// Status is shown on the dashboard.
type Status struct {
	Mode    string `json:"mode"`
	Running bool   `json:"running"`
	Iface   string `json:"iface"`
	Ports   []int  `json:"ports"`
	Error   string `json:"error,omitempty"`
}

type Service struct {
	hub *events.Hub
	st  *store.Store
	// Clients, if set, follows boot clients for the dashboard.
	Clients *clients.Tracker

	mu     sync.Mutex
	conns  []net.PacketConn
	status Status
	resp   *responder
	gen    int
	// lastErr is the last start error logged (a busy port is retried
	// without repeating it in the log)
	lastErr string
}

func New(hub *events.Hub, st *store.Store) *Service {
	return &Service{hub: hub, st: st, status: Status{Mode: settings.ModeOff}}
}

func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.status
	st.Ports = append([]int{}, s.status.Ports...)
	return st
}

// Apply stops the running listeners and starts new ones for cfg.
func (s *Service) Apply(cfg Config) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.conns {
		c.Close()
	}
	s.conns = nil
	s.gen++
	s.status = Status{Mode: cfg.Mode, Iface: cfg.Iface}

	if cfg.Mode == settings.ModeOff {
		s.hub.Info("dhcp", "", "", "DHCP off: set options 66/67 on your own DHCP server")
		return nil
	}
	if cfg.ServerIP == nil {
		return s.fail(errors.New("no server IP"))
	}
	r := &responder{cfg: cfg, now: time.Now, skip: s.Clients.SkipBoot}
	if cfg.Mode == settings.ModeFull {
		f := cfg.Full
		p, err := newPool(net.ParseIP(f.RangeStart), net.ParseIP(f.RangeEnd),
			[]net.IP{cfg.ServerIP, net.ParseIP(f.Gateway)}, time.Duration(f.LeaseMinutes)*time.Minute, s.st)
		if err != nil {
			return s.fail(err)
		}
		r.leases = p
	}
	s.resp = r
	ports := []int{dhcpv4.ServerPort}
	if cfg.Mode == settings.ModeProxy {
		ports = append(ports, 4011)
	}
	for _, port := range ports {
		c, err := listen(cfg.Iface, port)
		if err != nil {
			for _, c := range s.conns {
				c.Close()
			}
			s.conns = nil
			if portcheck.InUse(err) { // try again until the other program is gone
				gen := s.gen
				time.AfterFunc(15*time.Second, func() {
					s.mu.Lock()
					current := s.gen == gen
					s.mu.Unlock()
					if current {
						_ = s.Apply(cfg)
					}
				})
			}
			return s.fail(fmt.Errorf("%s (interface %s)", portcheck.Explain(err, "udp", port), cfg.Iface))
		}
		s.conns = append(s.conns, c)
		go s.serve(c, port, r, s.gen)
	}
	s.status.Running = true
	s.status.Ports = ports
	s.lastErr = ""
	what := "proxyDHCP (answers boot clients only)"
	if cfg.Mode == settings.ModeFull {
		what = fmt.Sprintf("full DHCP, range %s - %s", cfg.Full.RangeStart, cfg.Full.RangeEnd)
	}
	s.hub.Info("dhcp", "", cfg.ServerIP.String(), "%s on %s started", what, cfg.Iface)
	return nil
}

func (s *Service) fail(err error) error {
	s.status.Running = false
	s.status.Error = err.Error()
	if err.Error() != s.lastErr {
		s.hub.Error("dhcp", "", "", "DHCP not running: %v", err)
		s.lastErr = err.Error()
	}
	return err
}

func (s *Service) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.conns {
		c.Close()
	}
	s.conns = nil
	s.gen++
	s.status.Running = false
}

// track records boot clients, also those whose requests the real DHCP
// server answers (proxy mode): their REQUEST names the address they get.
func (s *Service) track(req *dhcpv4.DHCPv4, mac string) {
	c := classify(req)
	if s.Clients == nil || !c.bootClient() {
		return
	}
	ip := ""
	if req.MessageType() == dhcpv4.MessageTypeRequest {
		if rip := req.RequestedIPAddress(); rip != nil && !rip.IsUnspecified() {
			ip = rip.String()
		} else if !req.ClientIPAddr.IsUnspecified() {
			ip = req.ClientIPAddr.String()
		}
	}
	fw := ""
	if c.HasArch {
		fw = ArchName(c.Arch, true)
	}
	s.Clients.DHCP(mac, ip, fw)
}

func (s *Service) serve(c net.PacketConn, port int, r *responder, gen int) {
	buf := make([]byte, 4096)
	for {
		n, peer, err := c.ReadFrom(buf)
		if err != nil {
			s.mu.Lock()
			current := s.gen == gen
			if current {
				s.status.Running = false
				s.status.Error = err.Error()
			}
			s.mu.Unlock()
			if current {
				s.hub.Error("dhcp", "", "", "listener on port %d stopped: %v", port, err)
			}
			return
		}
		req, err := dhcpv4.FromBytes(append([]byte(nil), buf[:n]...))
		if err != nil {
			continue
		}
		mac := req.ClientHWAddr.String()
		if r.cfg.OwnMAC != "" && mac == r.cfg.OwnMAC {
			continue // our own network scan
		}
		s.track(req, mac)
		res := r.respond(req, port)
		if res == nil {
			continue
		}
		ip := ""
		if res.Resp != nil && !res.Resp.YourIPAddr.IsUnspecified() {
			ip = res.Resp.YourIPAddr.String()
		} else if !req.ClientIPAddr.IsUnspecified() {
			ip = req.ClientIPAddr.String()
		}
		if res.Warn {
			s.hub.Warn("dhcp", mac, ip, "%s", res.Log)
		} else {
			s.hub.Info("dhcp", mac, ip, "%s", res.Log)
		}
		if res.Resp == nil {
			continue
		}
		up, _ := peer.(*net.UDPAddr)
		dst := destination(req, res.Resp, up)
		if _, err := c.WriteTo(res.Resp.ToBytes(), dst); err != nil {
			s.hub.Error("dhcp", mac, ip, "send to %s: %v", dst, err)
		}
	}
}
