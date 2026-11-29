package share

import (
	"net"
	"net/netip"
	"slices"
	"testing"
)

const usual = net.FlagUp | net.FlagRunning | net.FlagBroadcast | net.FlagMulticast

func iface(name string, flags net.Flags, addrs ...string) Iface {
	i := Iface{Name: name, Flags: flags}
	for _, a := range addrs {
		i.Addrs = append(i.Addrs, netip.MustParseAddr(a))
	}
	return i
}

func TestPick(t *testing.T) {
	two := []Iface{iface("en0", usual, "192.168.3.5"), iface("en5", usual, "10.0.0.2")}
	for _, c := range []struct {
		name  string
		ifs   []Iface
		route string
		want  []string
	}{
		{"route first", two, "10.0.0.2", []string{"10.0.0.2", "192.168.3.5"}},
		{"vpn route", append(slices.Clone(two), iface("utun3", usual, "10.8.0.2")), "10.8.0.2", []string{"192.168.3.5", "10.0.0.2"}},
		{"public route", two, "8.8.8.8", []string{"192.168.3.5", "10.0.0.2"}},
		{"no route", two, "", []string{"192.168.3.5", "10.0.0.2"}},
		{"172 edges", []Iface{iface("en0", usual, "172.15.255.255", "172.16.0.1", "172.31.255.255", "172.32.0.1")}, "", []string{"172.16.0.1", "172.31.255.255"}},
		{"not private", []Iface{iface("en0", usual, "100.64.0.1", "169.254.1.1", "8.8.8.8", "fe80::1", "fd00::1", "127.0.0.1")}, "8.8.8.8", nil},
		{"mapped", []Iface{iface("en0", usual, "::ffff:192.168.1.2")}, "", []string{"192.168.1.2"}},
		{"repeated", []Iface{iface("en0", usual, "10.0.0.1", "10.0.0.1")}, "", []string{"10.0.0.1"}},
		{"down", []Iface{iface("en0", usual&^net.FlagUp, "10.0.0.1")}, "", nil},
		{"not running", []Iface{iface("en0", usual&^net.FlagRunning, "10.0.0.1")}, "", nil},
		{"loopback", []Iface{iface("lo0", usual|net.FlagLoopback, "10.0.0.1")}, "", nil},
		{"point to point", []Iface{iface("ppp0", usual|net.FlagPointToPoint, "10.0.0.1")}, "", nil},
		{"none", nil, "10.0.0.1", nil},
	} {
		var route netip.Addr
		if c.route != "" {
			route = netip.MustParseAddr(c.route)
		}
		var got []string
		for _, a := range pick(c.ifs, route) {
			got = append(got, a.String())
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	for _, name := range []string{"utun0", "bridge100", "br-1f", "docker0", "virbr0", "veth1", "vmnet8", "vmenet0", "awdl0", "llw0", "ap1"} {
		if got := pick([]Iface{iface(name, usual, "10.0.0.1")}, netip.Addr{}); len(got) != 0 {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestAddresses(t *testing.T) {
	for _, a := range Addresses() {
		if !a.Is4() || !a.IsPrivate() {
			t.Errorf("%v", a)
		}
	}
}
