package main

import (
	"encoding/json"
	"net"
	"strings"
	"testing"
)

func TestTetherRoute(t *testing.T) {
	for _, test := range []struct {
		pc, gw string
		bits   int
		want   bool
	}{
		{"10.123.45.220", "10.123.45.241", 24, true},
		{"192.168.43.5", "192.168.43.1", 24, true},
		{"172.21.8.25", "172.21.9.1", 23, true},
		{"192.168.1.2", "192.168.2.1", 24, false},
		{"192.168.43.1", "192.168.43.1", 24, false},
		{"192.168.43.1", "8.8.8.8", 24, false},
		{"127.0.0.1", "127.0.0.2", 8, false},
	} {
		if validRoute(net.ParseIP(test.pc), net.ParseIP(test.gw), test.bits) != test.want {
			t.Fatal(test)
		}
	}
}
func TestTetherConfirmation(t *testing.T) {
	routes := "192.168.0.1=192.168.0.40,10.123.45.241=10.123.45.220"
	addr := func(ip string) *net.TCPAddr { return &net.TCPAddr{IP: net.ParseIP(ip)} }
	pc := addr("10.123.45.220")
	phone := addr("10.123.45.241")
	if !isPhoneGateway(routes, pc, phone) || isPhoneGateway(routes, pc, addr("10.123.45.33")) || isPhoneGateway(routes, addr("192.168.0.40"), phone) {
		t.Fatal("route mismatch")
	}
	s := &Server{}
	s.set(generate())
	b := Beacon{Session: "phone", DropVersion: 1, Chunked: true}
	s.dropHeartbeat(b)
	j, e := s.prepareDrop(DropOffer{Kind: "file", Size: 2 << 20, WiFiRoutes: routes, Addresses: pc.IP.String()}, strings.NewReader("x"), true)
	if e != nil {
		t.Fatal(e)
	}
	var offer DropOffer
	if json.Unmarshal([]byte(s.dropHeartbeat(b)["Drop"]), &offer) != nil || offer.WiFiRoutes != routes || offer.Bluetooth {
		t.Fatal("offer")
	}
	b.ReverseID = j.offer.ID
	b.ReverseIP = phone.IP.String()
	b.ReversePort = 50555
	s.dropHeartbeat(b)
	select {
	case target := <-j.reverse:
		if target != "10.123.45.241:50555" {
			t.Fatal(target)
		}
	default:
		t.Fatal("no endpoint")
	}
}
func TestKeepPrimaryOnline(t *testing.T) {
	for _, tc := range []struct {
		states []uint32
		want   int
	}{
		{nil, -1}, {[]uint32{1}, -1}, {[]uint32{1, 1}, -1}, {[]uint32{1, 4}, 1}, {[]uint32{4, 1}, 0}, {[]uint32{1, 2, 3, 5, 6, 7, 0}, -1},
	} {
		if i := freeWLAN(tc.states); i != tc.want {
			t.Fatal(tc, i)
		}
	}
}
func TestLocalSourceWithVPN(t *testing.T) {
	addr := func(ip string, n int) net.IPNet { return net.IPNet{IP: net.ParseIP(ip), Mask: net.CIDRMask(n, 32)} }
	list := []net.IPNet{addr("10.0.0.1", 8), addr("10.123.45.220", 24), addr("192.168.137.1", 24)}
	for target, want := range map[string]string{"10.123.45.241": "10.123.45.220", "192.168.137.2": "192.168.137.1", "8.8.8.8": "", "192.168.138.2": "", "127.0.0.1": "", "invalid": ""} {
		if got := onLinkSource(list, target); got != want {
			t.Fatal(target, got)
		}
	}
	if onLinkSource(append(list, addr("192.168.137.3", 24)), "192.168.137.2") != "" {
		t.Fatal("ambiguous")
	}
}
func TestDirectWithVPN(t *testing.T) {
	b := Beacon{PhoneVPN: true, DirectEnabled: true, DirectSafe: true}
	if directReason(b, true) != "" {
		t.Fatal("VPN alone blocked")
	}
	b.DirectSafe = false
	b.DirectReason = "vpnUnknown"
	if directReason(b, true) == "" {
		t.Fatal("unknown uplink")
	}
}
