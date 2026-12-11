// Package netinfo lists network interfaces and picks the one easypxe serves on.
package netinfo

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
)

type Iface struct {
	Name     string   `json:"name"`
	MAC      string   `json:"mac"`
	Addrs    []string `json:"addrs"` // IPv4 in CIDR form
	Up       bool     `json:"up"`
	Default  bool     `json:"default"`  // carries the default route
	Eligible bool     `json:"eligible"` // up, not loopback, has IPv4
}

// virtual prefixes we never pick automatically (still selectable by hand).
var skipPrefixes = []string{"docker", "veth", "br-", "virbr", "lxc", "tailscale", "utun", "wg", "zt", "cni", "flannel", "vmnet", "bridge"}

func List() ([]Iface, error) {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	def := defaultRouteIface()
	out := []Iface{}
	for _, i := range ifs {
		it := Iface{Name: i.Name, MAC: i.HardwareAddr.String(), Up: i.Flags&net.FlagUp != 0, Default: i.Name == def, Addrs: []string{}}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
				it.Addrs = append(it.Addrs, n.String())
			}
		}
		it.Eligible = it.Up && i.Flags&net.FlagLoopback == 0 && len(it.Addrs) > 0
		if i.Flags&net.FlagLoopback != 0 {
			continue
		}
		out = append(out, it)
	}
	return out, nil
}

// Resolved is the interface and address easypxe serves on.
type Resolved struct {
	Iface string
	IP    net.IP     // advertised server IP
	Net   *net.IPNet // subnet of IP on Iface (nil if IP was overridden and is not on the iface)
}

// Resolve picks the interface (name "" = automatic) and the server IP
// (ip "" = first IPv4 of the interface).
func Resolve(name, ip string) (Resolved, error) {
	ifs, err := List()
	if err != nil {
		return Resolved{}, err
	}
	var pick *Iface
	if name != "" {
		for i := range ifs {
			if ifs[i].Name == name {
				pick = &ifs[i]
			}
		}
		if pick == nil {
			return Resolved{}, fmt.Errorf("interface %q not found", name)
		}
	} else {
		pick = auto(ifs)
		if pick == nil {
			return Resolved{}, errors.New("no usable network interface found (up, with an IPv4 address)")
		}
	}
	r := Resolved{Iface: pick.Name}
	for _, a := range pick.Addrs {
		aip, n, _ := net.ParseCIDR(a)
		if ip == "" || aip.Equal(net.ParseIP(ip)) {
			r.IP, r.Net = aip.To4(), n
			break
		}
	}
	if r.IP == nil && ip != "" {
		r.IP = net.ParseIP(ip).To4() // override not on this iface, e.g. behind NAT
	}
	if r.IP == nil {
		return r, fmt.Errorf("interface %s has no IPv4 address", pick.Name)
	}
	return r, nil
}

func auto(ifs []Iface) *Iface {
	var first *Iface
	for i := range ifs {
		it := &ifs[i]
		if !it.Eligible || virtual(it.Name) {
			continue
		}
		if it.Default {
			return it
		}
		if first == nil {
			first = it
		}
	}
	return first
}

func virtual(name string) bool {
	for _, p := range skipPrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// defaultRouteIface reads /proc/net/route (Linux); "" elsewhere.
func defaultRouteIface() string {
	f, err := os.Open("/proc/net/route")
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) > 2 && fs[1] == "00000000" && fs[0] != "Iface" {
			return fs[0]
		}
	}
	return ""
}
