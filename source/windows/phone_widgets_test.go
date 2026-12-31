package main

import (
	"encoding/json"
	"image/png"
	"os"
	"testing"
)

func TestPhoneLayoutAndPersistence(t *testing.T) {
	a := orbitDefault()
	if a.exampleFrame(0) != sampleFrame(0) {
		t.Fatal("old layouts changed")
	}
	a.phoneStyle = phoneStyle{PhoneItems: "tbpzlsn", PhoneGap: 16, PhoneLow: 18, PhoneCustom: true, PhoneTint: 0xabcdef, PhoneOffline: true, PhoneRight: true}
	path := t.TempDir() + "/dock.json"
	if err := writePanelAppearance(path, a); err != nil || readPanelAppearance(path) != a {
		t.Fatal("settings roundtrip", err)
	}
	f := a.widgetFrame(islandCompactFrame(9, 3), true)
	if f.W > noticeSurfaceWidth-44 || f.H != 42 {
		t.Fatal(f)
	}
	if a.exampleFrame(0).W < a.widgetWidth()+24 {
		t.Fatal("padding")
	}
	if a.exampleFrame(2) != sampleFrame(2) {
		t.Fatal("widget overlays an expanded view")
	}
	a.PhoneIdleOnly = true
	if a.widgetFrame(islandCompactFrame(6, 2), true) != islandCompactFrame(6, 2) {
		t.Fatal("idle visibility")
	}
	good, _ := json.Marshal(a)
	if v, e := decodePanelDraft(string(good)); e != nil || v != a {
		t.Fatal(e)
	}
	for _, bad := range []string{"bb", "?", "tbpzlns+"} {
		a.PhoneItems = bad
		raw, _ := json.Marshal(a)
		if _, e := decodePanelDraft(string(raw)); e == nil {
			t.Fatal("invalid layout", bad)
		}
	}
}
func TestPhoneSnapshot(t *testing.T) {
	on := true
	b := Beacon{Battery: 8, Eco: true, Charging: true, Locked: true, Listener: 2, ScreenOn: &on}
	p := snapshotPhone(b, true, true)
	if !p.BLE || !p.ScreenKnown || !p.ScreenOn || p.Listener != 2 || p.Percent != 8 || !p.Charging || !p.Locked {
		t.Fatal(p)
	}
	b.LAN = true
	if p = snapshotPhone(b, true, true); !p.LAN || p.BLE {
		t.Fatal("LAN")
	}
	if snapshotPhone(b, false, true) != (phoneSnapshot{}) {
		t.Fatal("stale data exposed")
	}
	if p = snapshotPhone(Beacon{}, true, false); p.Percent != -1 || p.Known {
		t.Fatal("old client")
	}
}
func TestPhonePaint(t *testing.T) {
	a := orbitDefault()
	a.PhoneItems = "tbpzlsn"
	for _, scale := range []float64{.5, 1, 1.4, 2.4} {
		b := edgeBuffer{make([]uint32, 900*130), 900, 130, scale}
		for i := -1; i <= 100; i++ {
			p := samplePhone
			p.Percent = i
			p.LAN = i%2 == 0
			p.Locked = i%3 == 0
			p.ScreenOn = i%2 != 0
			p.Charging = i%4 == 0
			p.Listener = i%3 + 1
			clear(b.pix)
			a.paintPhone(b, 170, 38, 1, p)
			count := 0
			for j, v := range b.pix {
				if v != 0 {
					count++
					if x := float64(j%b.w) / scale; x < 170-a.widgetWidth()/2-3 || x > 170+a.widgetWidth()/2+3 {
						t.Fatal("overflow", i, x)
					}
				}
			}
			if count < 30 {
				t.Fatal(i, count)
			}
		}
	}
	if path := os.Getenv("NEXORA_PHONE_SAMPLE"); path != "" {
		file, e := os.Create(path)
		if e != nil {
			t.Fatal(e)
		}
		defer file.Close()
		a.Scale = 140
		if e = png.Encode(file, panelPreview(a, 640, 174, 0)); e != nil {
			t.Fatal(e)
		}
	}
}

func TestPhoneEventsCoalesce(t *testing.T) {
	var count int
	s := Server{phoneNotify: func() { count++ }}
	p := samplePhone
	s.publishPhone(p)
	for i := 0; i < 100; i++ {
		s.publishPhone(p)
	}
	if count != 1 {
		t.Fatal("identical heartbeats trigger repaints")
	}
	p.Percent--
	s.publishPhone(p)
	p.Listener = 2
	s.publishPhone(p)
	s.publishPhone(phoneSnapshot{})
	if count != 4 {
		t.Fatal("missing change", count)
	}
}
