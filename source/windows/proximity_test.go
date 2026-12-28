package main

import (
	"encoding/base64"
	"encoding/hex"
	"testing"
	"time"
)

func TestProximityHysteresis(t *testing.T) {
	p := proximityState{enabled: true}
	now := time.Now()
	tag := p.heartbeat(Beacon{Session: "phone", Proximity: true}, now)
	if decoded, e := base64.RawURLEncoding.DecodeString(tag); e != nil || len(decoded) != 16 || len(tag) != 22 {
		t.Fatal("BLE token must encode exactly 16 bytes using unpadded base64url")
	}
	for i := 0; i < 4; i++ {
		p.sample("wrong", -30, now.Add(time.Duration(i)*time.Second))
	}
	if p.samples != 0 {
		t.Fatal("foreign advertisement")
	}
	p.sample(tag, -50, now)
	p.sample(tag, -50, now.Add(100*time.Millisecond))
	if p.nearby(now) {
		t.Fatal("single burst")
	}
	p.sample(tag, -50, now.Add(time.Second))
	p.sample(tag, -50, now.Add(2*time.Second))
	if !p.nearby(now.Add(2 * time.Second)) {
		t.Fatal("near not detected")
	}
	p.sample(tag, -60, now.Add(3*time.Second))
	if !p.nearby(now.Add(3 * time.Second)) {
		t.Fatal("hysteresis")
	}
	for i := 4; i < 10; i++ {
		p.sample(tag, -82, now.Add(time.Duration(i)*time.Second))
	}
	if p.nearby(now.Add(9 * time.Second)) {
		t.Fatal("far remained near")
	}
	if p.heartbeat(Beacon{Session: "other", Proximity: true}, now.Add(10*time.Second)) == tag || p.samples != 0 {
		t.Fatal("session change")
	}
	if p.heartbeat(Beacon{Session: "other"}, now.Add(11*time.Second)) != "" {
		t.Fatal("old client should not advertise")
	}
}
func TestProximityExpires(t *testing.T) {
	p := proximityState{enabled: true}
	now := time.Now()
	tag := p.heartbeat(Beacon{Session: "a", Proximity: true}, now)
	for i := 0; i < 3; i++ {
		p.sample(tag, -45, now.Add(time.Duration(i)*time.Second))
	}
	if p.nearby(now.Add(15 * time.Second)) {
		t.Fatal("stale signal")
	}
	next := p.heartbeat(Beacon{Session: "a", Proximity: true}, now.Add(time.Minute))
	if next == tag {
		t.Fatal("tag not rotated")
	}
	p.sample(tag, -45, now.Add(time.Minute))
	if p.nearby(now.Add(time.Minute)) {
		t.Fatal("expired token")
	}
}

func TestProximityUUIDRoundTrip(t *testing.T) {
	p := proximityState{enabled: true}
	now := time.Now()
	token := p.heartbeat(Beacon{Session: "phone", Proximity: true}, now)
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 16 {
		t.Fatal("wrong token")
	}
	if proximityUUIDToken(hex.EncodeToString(raw)) != token {
		t.Fatal("UUID mismatch")
	}
	if proximityUUIDToken("12345678901234567890123456789012") != "" {
		t.Fatal("accepted foreign UUID")
	}
	if proximityUUIDToken("5042") != "" {
		t.Fatal("accepted truncated UUID")
	}
	p.sample(proximityUUIDToken(hex.EncodeToString(raw)), -50, now)
	if p.samples != 1 {
		t.Fatal("UUID lost")
	}
}

func TestProximitySparseSamplesAndCalibration(t *testing.T) {
	p := proximityState{enabled: true, threshold: -77}
	now := time.Now()
	tag := p.heartbeat(Beacon{Session: "phone", Proximity: true}, now)
	p.sample(tag, -55, now)
	if p.position(now) != "уточняю близость" {
		t.Fatal("unconfirmed sample mislabeled")
	}
	p.sample(tag, -55, now.Add(6*time.Second))
	p.sample(tag, -55, now.Add(9*time.Second))
	if !p.nearby(now.Add(16 * time.Second)) {
		t.Fatal("short scan gap lost nearby state")
	}
	if p.nearby(now.Add(21 * time.Second)) {
		t.Fatal("stale signal retained")
	}
	p.sample(tag, -79, now.Add(22*time.Second))
	p.sample(tag, -79, now.Add(23*time.Second))
	p.sample(tag, -79, now.Add(24*time.Second))
	if !p.nearby(now.Add(24 * time.Second)) {
		t.Fatal("calibration margin not applied")
	}
}

func TestLaptopRSSILegacyThreshold(t *testing.T) {
	p := proximityState{enabled: true, threshold: -45}
	now := time.Now()
	tag := p.heartbeat(Beacon{Session: "phone", Proximity: true}, now)
	for i := 0; i < 3; i++ {
		p.sample(tag, -62, now.Add(time.Duration(i)*time.Second))
	}
	if !p.nearby(now.Add(2*time.Second)) || p.enterThreshold() != -67 {
		t.Fatal("old -48 calibration blocked nearby phone")
	}
	for i := 3; i < 15; i++ {
		p.sample(tag, -85, now.Add(time.Duration(i)*time.Second))
	}
	if p.nearby(now.Add(14 * time.Second)) {
		t.Fatal("distant phone retained")
	}
}
