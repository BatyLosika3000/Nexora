package main

import (
	"golang.org/x/sys/windows"
	"net"
	"runtime"
	"strings"
	"unsafe"
)

func init() {
	localWiFiSource = wifiInfo
	lanOnLink = func(host string) string { return wifiInfoModeLAN(host) }
	lanNetworks = func() []net.IPNet {
		allowed := map[string]bool{}
		for _, ip := range strings.Split(addressesLAN(), ",") {
			allowed[ip] = true
		}
		ifs, _ := net.Interfaces()
		var out []net.IPNet
		for _, i := range ifs {
			if i.Flags&net.FlagUp == 0 {
				continue
			}
			as, _ := i.Addrs()
			for _, a := range as {
				if n, ok := a.(*net.IPNet); ok && allowed[n.IP.String()] {
					out = append(out, *n)
				}
			}
		}
		return out
	}
	lanEnableBroadcast = func(c *net.UDPConn) error {
		raw, e := c.SyscallConn()
		if e != nil {
			return e
		}
		var sockErr error
		e = raw.Control(func(fd uintptr) {
			sockErr = windows.SetsockoptInt(windows.Handle(fd), windows.SOL_SOCKET, windows.SO_BROADCAST, 1)
		})
		if e != nil {
			return e
		}
		return sockErr
	}
	physicalWiFiSource = func(host string) string { return wifiInfoMode(host, true) }
}
func wifiRoutes() string   { return wifiInfo("") }
func addresses() string    { return collectAddresses(false) }
func addressesLAN() string { return collectAddresses(true) }
func collectAddresses(lan bool) string {
	n := uint32(16384)
	for i := 0; i < 3 && n <= 4<<20; i++ {
		buf := make([]byte, n)
		a := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		e := windows.GetAdaptersAddresses(windows.AF_INET, 0, 0, a, &n)
		if e == windows.ERROR_BUFFER_OVERFLOW {
			continue
		}
		if e != nil {
			return ""
		}
		ips := []string{}
		seen := map[string]bool{}
		for ; a != nil; a = a.Next {
			if a.OperStatus != windows.IfOperStatusUp || !transferAdapter(windows.UTF16PtrToString(a.FriendlyName), windows.UTF16PtrToString(a.Description), a.IfType) {
				continue
			}
			if lan && !physicalLAN(windows.UTF16PtrToString(a.FriendlyName), windows.UTF16PtrToString(a.Description), a.IfType) {
				continue
			}
			for u := a.FirstUnicastAddress; u != nil; u = u.Next {
				if u.Address.Sockaddr == nil {
					continue
				}
				ip := u.Address.IP().To4()
				if ip != nil && ip.IsPrivate() && !seen[ip.String()] {
					seen[ip.String()] = true
					ips = append(ips, ip.String())
				}
			}
		}
		runtime.KeepAlive(buf)
		return strings.Join(ips, ",")
	}
	return ""
}
func wifiInfo(host string) string { return wifiInfoMode(host, false) }
func wifiInfoMode(host string, physical bool) string {
	return wifiInfoModeInternal(host, physical, false)
}
func wifiInfoModeLAN(host string) string { return wifiInfoModeInternal(host, false, true) }
func wifiInfoModeInternal(host string, physical, lan bool) string {
	n := uint32(16384)
	for i := 0; i < 3 && n <= 4<<20; i++ {
		buf := make([]byte, n)
		a := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		e := windows.GetAdaptersAddresses(windows.AF_INET, windows.GAA_FLAG_INCLUDE_GATEWAYS, 0, a, &n)
		if e == windows.ERROR_BUFFER_OVERFLOW {
			continue
		}
		if e != nil {
			return ""
		}
		routes := []string{}
		var candidates []net.IPNet
		for ; a != nil; a = a.Next {
			if a.OperStatus != windows.IfOperStatusUp || !transferAdapter(windows.UTF16PtrToString(a.FriendlyName), windows.UTF16PtrToString(a.Description), a.IfType) {
				continue
			}
			if host != "" {
				if lan && !physicalLAN(windows.UTF16PtrToString(a.FriendlyName), windows.UTF16PtrToString(a.Description), a.IfType) {
					continue
				}
				if physical && !physicalWLAN(windows.UTF16PtrToString(a.FriendlyName), windows.UTF16PtrToString(a.Description), a.IfType) {
					continue
				}
				for u := a.FirstUnicastAddress; u != nil; u = u.Next {
					if u.Address.Sockaddr != nil {
						ip := u.Address.IP().To4()
						if ip != nil {
							candidates = append(candidates, net.IPNet{IP: append(net.IP(nil), ip...), Mask: net.CIDRMask(int(u.OnLinkPrefixLength), 32)})
						}
					}
				}
				continue
			}
			if a.IfType != windows.IF_TYPE_IEEE80211 {
				continue
			}
			for g := a.FirstGatewayAddress; g != nil; g = g.Next {
				if g.Address.Sockaddr == nil {
					continue
				}
				gw := g.Address.IP()
				for u := a.FirstUnicastAddress; u != nil; u = u.Next {
					if u.Address.Sockaddr == nil {
						continue
					}
					ip := u.Address.IP()
					if validRoute(ip, gw, int(u.OnLinkPrefixLength)) && len(routes) < 8 {
						routes = append(routes, gw.String()+"="+ip.String())
					}
				}
			}
		}
		runtime.KeepAlive(buf)
		if host != "" {
			return onLinkSource(candidates, host)
		}
		return strings.Join(routes, ",")
	}
	return ""
}
