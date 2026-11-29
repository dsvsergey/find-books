package share

import (
	"net"
	"net/netip"
	"regexp"
	"slices"
)

// Iface is a network interface of this computer.
type Iface struct {
	Name  string
	Flags net.Flags
	Addrs []netip.Addr
}

// notHome are interfaces that no phone in the home network reaches: tunnels,
// bridges and networks of virtual machines.
var notHome = regexp.MustCompile(`^(utun|bridge|br-|docker|virbr|veth|vmnet|vmenet|awdl|llw|ap\d)`)

// pick returns the private IPv4 addresses, the one that the default route
// uses first.
func pick(ifs []Iface, route netip.Addr) []netip.Addr {
	var out []netip.Addr
	for _, i := range ifs {
		const need, refuse = net.FlagUp | net.FlagRunning, net.FlagLoopback | net.FlagPointToPoint
		if i.Flags&need != need || i.Flags&refuse != 0 || notHome.MatchString(i.Name) {
			continue
		}
		for _, a := range i.Addrs {
			a = a.Unmap()
			if a.Is4() && a.IsPrivate() && !slices.Contains(out, a) {
				out = append(out, a)
			}
		}
	}
	if i := slices.Index(out, route); i > 0 {
		out = slices.Insert(slices.Delete(out, i, i+1), 0, route)
	}
	return out
}

// Addresses returns where a phone in the same network may reach this
// computer, the most likely first.
func Addresses() []netip.Addr {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var all []Iface
	for _, i := range ifs {
		as, err := i.Addrs()
		if err != nil {
			continue
		}
		known := Iface{Name: i.Name, Flags: i.Flags}
		for _, a := range as {
			if p, err := netip.ParsePrefix(a.String()); err == nil {
				known.Addrs = append(known.Addrs, p.Addr())
			}
		}
		all = append(all, known)
	}
	return pick(all, route())
}

// route returns the address that packets to the internet leave from. Opening
// a UDP socket sends nothing.
func route() netip.Addr {
	c, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return netip.Addr{}
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap()
}
