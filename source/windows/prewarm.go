package main

import (
	"net"
	"strings"
	"time"
)

// The GATT lease alone does not establish that the phone's Wi-Fi is unchanged.
// Prewarming additionally requires recent authenticated address observations.
const prewarmFreshness = 12 * time.Second

type prewarmState struct {
	enabled, linked, nearby, paired, online bool
	age                                     time.Duration
	arrival                                 time.Time
	beacon                                  Beacon
}

func (s *Server) prewarmSnapshot(now time.Time) (prewarmState, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.radio.info
	p := prewarmState{
		enabled: s.prewarmEnabled && !b.LAN,
		arrival: s.proximity.arrival,
		linked:  s.wakeReady && b.WakeLinked,
		nearby:  s.proximity.nearby(now) && s.proximity.session == b.Session,
		paired:  s.identity.Install != "" && b.Session != "",
		online:  s.radio.fresh(now),
		age:     now.Sub(s.radio.last),
		beacon:  b,
	}
	return p, s.drop != nil || s.idleDirect != nil || s.upload != nil
}

// Deliberately fail closed on missing address information. A shared physical
// Wi-Fi subnet, a phone hotspot's gateway, or another on-link candidate all
// take priority over background publication. TLS still establishes reachability.
func prewarmRouteReason(b Beacon, ips, routes string, physical, onLink func(string) string) string {
	if !b.WiFiIPv4Known || !b.LocalIPv4Known || physical == nil || onLink == nil {
		return localText("ожидание адресов сети")
	}
	if !privateIPv4List(ips, false) || !privateIPv4List(b.LocalIPv4, false) || !privateIPv4List(b.WiFiIPv4, true) {
		return localText("ожидание адресов сети")
	}
	if preferLAN(b, ips, physical) {
		return localText("общий Wi-Fi · без подготовки")
	}
	// The Android LocalIPv4 list also includes tethering addresses. Check both
	// lists independently, as they are collected on different schedules.
	if !preferPrepared(b, routes, onLink) {
		return localText("локальная сеть / точка телефона · без подготовки")
	}
	if b.WiFiIPv4 != "" {
		for _, host := range strings.Split(b.WiFiIPv4, ",") {
			if routeClient(routes, host) != "" || onLink(host) != "" || physical(host) != "" {
				return localText("локальная сеть · без подготовки")
			}
		}
	}
	return ""
}

func privateIPv4List(value string, allowEmpty bool) bool {
	if value == "" {
		return allowEmpty
	}
	for _, raw := range strings.Split(value, ",") {
		ip := net.ParseIP(raw)
		if ip.To4() == nil || !ip.IsPrivate() {
			return false
		}
	}
	return true
}

func (p prewarmState) reason(ips, routes string, physical, onLink func(string) string) string {
	if !p.enabled || p.beacon.LAN {
		return localText("выключена")
	}
	if !p.online || !p.paired || !p.linked || !p.nearby {
		return localText("ожидание близости BLE")
	}
	if p.age < 0 || p.age >= prewarmFreshness {
		return localText("ожидание свежего статуса телефона")
	}
	// Report the shared LAN decision even if Android cannot use concurrent Wi-Fi.
	// Do not infer Direct permission from the presence of a SIM or a VPN.
	if p.beacon.WiFiIPv4Known && physical != nil && preferLAN(p.beacon, ips, physical) {
		return localText("общий Wi-Fi · без подготовки")
	}
	if directReason(p.beacon, true) != "" {
		return localText("ожидание безопасной сети")
	}
	return prewarmRouteReason(p.beacon, ips, routes, physical, onLink)
}

// BLE proximity can shorten a wait. It never authorizes a connection.
// Direct still requires an up-to-date authenticated uplink preflight.
func (p prewarmState) present() bool {
	return p.enabled && !p.beacon.LAN && p.online && p.paired && p.linked && p.nearby
}

// One short opportunity per approach. A stationary phone must never
// cause repeated publisher creation or periodic GATT status requests.
func (p prewarmState) approaching(now time.Time) bool {
	return p.present() && !p.arrival.IsZero() && !now.Before(p.arrival) && now.Sub(p.arrival) < prewarmFreshness
}

func (s *Server) nearbyDirect(b Beacon, ips, routes string) bool {
	now := time.Now()
	p, _ := s.prewarmSnapshot(now)
	if !p.present() || b.LAN || b.Session != p.beacon.Session || p.age < 0 || p.age > directStatusFresh {
		return false
	}
	return directReason(b, true) == "" && p.reason(ips, routes, physicalWiFiSource, localWiFiSource) == "" && prewarmRouteReason(b, ips, routes, physicalWiFiSource, localWiFiSource) == ""
}
