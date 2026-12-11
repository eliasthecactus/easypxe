package dhcp

import (
	"encoding/binary"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/eliasthecactus/easypxe/internal/store"
)

func ip2u(ip net.IP) uint32 { return binary.BigEndian.Uint32(ip.To4()) }
func u2ip(u uint32) net.IP {
	b := make(net.IP, 4)
	binary.BigEndian.PutUint32(b, u)
	return b
}

// pool is the full-mode address pool. Leases are persisted in the store so
// clients keep their address across restarts.
type pool struct {
	mu         sync.Mutex
	start, end uint32
	exclude    map[uint32]bool // server IP, gateway
	leaseTime  time.Duration
	byMAC      map[string]store.Lease
	offers     map[string]offer // short reservations between OFFER and REQUEST
	declined   map[uint32]time.Time
	st         *store.Store
	now        func() time.Time
}

type offer struct {
	ip  uint32
	exp time.Time
}

const offerHold = 60 * time.Second

func newPool(start, end net.IP, exclude []net.IP, leaseTime time.Duration, st *store.Store) (*pool, error) {
	p := &pool{
		start: ip2u(start), end: ip2u(end), exclude: map[uint32]bool{},
		leaseTime: leaseTime, byMAC: map[string]store.Lease{}, offers: map[string]offer{},
		declined: map[uint32]time.Time{}, st: st, now: time.Now,
	}
	for _, ip := range exclude {
		if ip != nil && ip.To4() != nil {
			p.exclude[ip2u(ip)] = true
		}
	}
	if st != nil {
		ls, err := st.Leases()
		if err != nil {
			return nil, err
		}
		for _, l := range ls {
			if ip := net.ParseIP(l.IP); ip != nil && p.inRange(ip2u(ip)) {
				p.byMAC[l.MAC] = l
			}
		}
	}
	return p, nil
}

func (p *pool) inRange(u uint32) bool { return u >= p.start && u <= p.end && !p.exclude[u] }

// holder returns the MAC that currently holds u (active lease or open offer).
func (p *pool) holder(u uint32) string {
	now := p.now()
	for mac, l := range p.byMAC {
		if ip2u(net.ParseIP(l.IP)) == u && l.Expires.After(now) {
			return mac
		}
	}
	for mac, o := range p.offers {
		if o.ip == u && o.exp.After(now) {
			return mac
		}
	}
	if t, ok := p.declined[u]; ok && t.After(now) {
		return "declined"
	}
	return ""
}

func (p *pool) free(u uint32, mac string) bool {
	if !p.inRange(u) {
		return false
	}
	h := p.holder(u)
	return h == "" || h == mac
}

var errPoolFull = errors.New("address pool exhausted")

func (p *pool) Offer(mac string, requested net.IP) (net.IP, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	pick := uint32(0)
	if o, ok := p.offers[mac]; ok && p.free(o.ip, mac) {
		pick = o.ip
	} else if l, ok := p.byMAC[mac]; ok && p.free(ip2u(net.ParseIP(l.IP)), mac) {
		pick = ip2u(net.ParseIP(l.IP))
	} else if requested != nil && requested.To4() != nil && p.free(ip2u(requested), mac) {
		pick = ip2u(requested)
	} else {
		for u := p.start; u <= p.end && u >= p.start; u++ {
			if p.free(u, mac) {
				pick = u
				break
			}
		}
	}
	if pick == 0 {
		return nil, errPoolFull
	}
	p.offers[mac] = offer{ip: pick, exp: p.now().Add(offerHold)}
	return u2ip(pick), nil
}

func (p *pool) Ack(mac string, ip net.IP, hostname string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if ip.To4() == nil || !p.free(ip2u(ip), mac) {
		return false
	}
	delete(p.offers, mac)
	l := store.Lease{MAC: mac, IP: ip.String(), Hostname: hostname, Expires: p.now().Add(p.leaseTime)}
	// Another MAC's expired lease on this IP is replaced.
	for m, old := range p.byMAC {
		if old.IP == l.IP && m != mac {
			delete(p.byMAC, m)
		}
	}
	p.byMAC[mac] = l
	if p.st != nil {
		_ = p.st.SaveLease(l)
	}
	return true
}

func (p *pool) Release(mac string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.offers, mac)
	if l, ok := p.byMAC[mac]; ok {
		l.Expires = p.now()
		p.byMAC[mac] = l
		if p.st != nil {
			_ = p.st.SaveLease(l)
		}
	}
}

func (p *pool) Decline(mac string, ip net.IP) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.offers, mac)
	if ip != nil && ip.To4() != nil {
		p.declined[ip2u(ip)] = p.now().Add(10 * time.Minute)
	}
	if l, ok := p.byMAC[mac]; ok && net.ParseIP(l.IP).Equal(ip) {
		delete(p.byMAC, mac)
		if p.st != nil {
			_ = p.st.DeleteLease(mac)
		}
	}
}
