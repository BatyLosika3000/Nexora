package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestHomeLANPriority(t *testing.T) {
	old := physicalWiFiSource
	defer func() { physicalWiFiSource = old }()
	physicalWiFiSource = func(host string) string {
		if host == "192.168.245.138" {
			return "192.168.245.178"
		}
		return ""
	}
	b := Beacon{Session: "phone", DropVersion: 1, UploadVersion: 1, Chunked: true,
		WiFiIPv4Known: true, WiFiIPv4: "192.168.245.138", DirectEnabled: true, DirectSafe: true}
	ips := "192.168.245.178"
	if !preferLAN(b, ips, physicalWiFiSource) {
		t.Fatal("LAN not detected")
	}
	if preferLAN(b, "192.168.10.1", physicalWiFiSource) {
		t.Fatal("wrong interface")
	}
	for _, size := range []int64{0, 123, 1 << 20, 2 << 20} {
		s := new(Server)
		s.set(generate())
		s.dropHeartbeat(b)
		j, e := s.prepareDropMode(DropOffer{Kind: "file", Size: size, Addresses: ips}, bytes.NewReader(nil), true, true)
		if e != nil || !j.offer.LANOnly || j.offer.Bluetooth || j.fastWarm {
			t.Fatalf("size %d: %+v %v", size, j, e)
		}
		if s.publishDirect(j, "ssid", "key", ips) {
			t.Fatal("Direct forbidden")
		}
		// Tests use actual loopback listeners and cancel before any network exchange.
		s.finishDrop(j)
		s.uploadRoot = t.TempDir()
		s.uploadAddresses = func() (string, string) { return ips, "" }
		s.mu.Lock()
		r := s.beginUploadLocked(uploadRequest{ID: strings.Repeat("a", 32), Name: "f", SHA256: strings.Repeat("b", 64), Size: size, Session: "phone", WiFiIPv4Known: true, WiFiIPv4: b.WiFiIPv4})
		u := s.upload
		if r["Status"] != "ready" || u == nil || !u.drop.offer.LANOnly || u.drop.offer.Bluetooth {
			s.mu.Unlock()
			t.Fatalf("upload %d: %v", size, r)
		}
		s.abortUploadLocked(u, "cancelled")
		s.mu.Unlock()
	}
	b.WiFiIPv4 = "192.168.8.12"
	if preferLAN(b, ips, physicalWiFiSource) {
		t.Fatal("different network")
	}
	if physicalWLAN("vEthernet", "virtual", 71) || physicalWLAN("Wi-Fi Direct", "Microsoft", 71) || !physicalWLAN("Wi-Fi", "AMD", 71) {
		t.Fatal("physical adapter classification")
	}
}
func TestPersistentRadioLease(t *testing.T) {
	r := radio{}
	r.heartbeat(Beacon{PersistentRadio: true})
	now := time.Now()
	r.last = now.Add(-15 * time.Second)
	if !r.fresh(now) {
		t.Fatal("missed heartbeat")
	}
	r.last = now.Add(-23 * time.Second)
	if r.fresh(now) {
		t.Fatal("stale should be offline")
	}
	if wakeRetryDelay(0) != time.Second || wakeRetryDelay(99) != 8*time.Second {
		t.Fatal("retry bounds")
	}
}
