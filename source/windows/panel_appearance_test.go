package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPanelAppearanceRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "appearance.json")
	defaults := defaultPanelAppearance()
	if readPanelAppearance(p) != defaults {
		t.Fatal("missing defaults")
	}
	a := defaults
	a.Scale = 135
	a.Opacity = 55
	a.Position = 0
	a.Offset = 12
	a.Corners = 20
	a.Speed = 150
	a.Primary = true
	a.Monitor = "DISPLAY2"
	a.Background = 0x123456
	a.Text = 0xeeeeee
	a.Accent = 0x3377ff
	if err := writePanelAppearance(p, a); err != nil {
		t.Fatal(err)
	}
	if got := readPanelAppearance(p); got != a {
		t.Fatal(got, a)
	}
	if err := writePanelAppearance(p, defaults); err != nil {
		t.Fatal(err)
	}
	if got := readPanelAppearance(p); got != defaults {
		t.Fatal(got)
	}
	if err := os.WriteFile(p, []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := readPanelAppearance(p); got != defaults {
		t.Fatal(got)
	}
	if err := os.WriteFile(p, []byte(`{"scale":999,"opacity":0,"centerWidth":1,"position":-5,"corners":-9,"speed":0,"offset":99}`), 0600); err != nil {
		t.Fatal(err)
	}
	got := readPanelAppearance(p)
	if got.Scale != 140 || got.Opacity != 45 || got.Position != 0 || got.Corners != 0 || got.Speed != 50 || got.Offset != 32 || got.Accent != defaults.Accent {
		t.Fatal(got)
	}
}
func TestPanelAppearanceGeometry(t *testing.T) {
	a := defaultPanelAppearance()
	if a.raised() != islandRaised || a.button() != islandButton || a.muted() != islandMuted || a.contour(398, 78) != newNoticeContour(398, 78) {
		t.Fatal("default mismatch")
	}
	for _, p := range []int{0, 50, 100} {
		a.Position = p
		for _, bounds := range [][2]int32{{0, 1920}, {-1920, 0}, {-100, 300}} {
			x := a.center(bounds[0], bounds[1], 500)
			if bounds[1]-bounds[0] >= 500 && (x-250 < bounds[0] || x+250 > bounds[1]) {
				t.Fatal(x, bounds)
			}
			if p == 50 && x != (bounds[0]+bounds[1])/2 {
				t.Fatal("not centered", x)
			}
		}
	}
	a.Scale = 140
	if a.scaledDPI(96, 1920) != 134 || a.scaledDPI(192, 600)*panelReserveWidth > 600*96 {
		t.Fatal("DPI fit")
	}
	a.Corners = 0
	c := a.contour(398, 78)
	if c.r != 0 || c.flare != 0 || !c.hit(0, 0, 0) {
		t.Fatal(c)
	}
	a.Speed = 200
	if a.duration(islandOpen) != 210*time.Millisecond {
		t.Fatal("fast")
	}
	a.Speed = 50
	if a.duration(islandClose) != 1260*time.Millisecond {
		t.Fatal("slow")
	}
	for _, v := range []string{"#aabbcc", "AABBCC"} {
		n, e := parsePanelColor(v)
		if e != nil || n != 0xaabbcc {
			t.Fatal(n, e)
		}
	}
	for _, v := range []string{"#123", "whatever", "#00000z", "1234567"} {
		if _, e := parsePanelColor(v); e == nil {
			t.Fatal("invalid color", v)
		}
	}
}

func TestUnifiedPanelScale(t *testing.T) {
	a := defaultPanelAppearance()
	for _, dpi := range []int{96, 120, 144, 192} {
		for _, percent := range []int{80, 100, 140} {
			a.Scale = percent
			effective := a.scaledDPI(dpi, 3840)
			if effective != (dpi*percent+50)/100 {
				t.Fatal(dpi, percent, effective)
			}
			for _, frame := range []islandFrame{playerFrame(true), playerFrame(false), islandCompactFrame(3, 2), islandCardFrame(&edgeEvent{progress: true}), {W: popupWidth, H: float64(historyHeight(4)), Card: 1}} {
				w := panelPixels(int(frame.W), effective)
				expected := (int(frame.W)*effective + 48) / 96
				if w != expected {
					t.Fatal(frame, w, expected)
				}
			}
			for _, r := range [][4]int{{popupWidth - 46, 8, 32, 28}, {popupWidth - 58, 98, 36, 34}, {18, 66, 410, 144}, {31, 212, 338, 24}} {
				x, y, w, h := panelPixelBounds(r[0], r[1], r[2], r[3], effective)
				if !panelHit(x, y, r[0], r[1], r[2], r[3], effective) || !panelHit(x+w-1, y+h-1, r[0], r[1], r[2], r[3], effective) || panelHit(x+w, y, r[0], r[1], r[2], r[3], effective) {
					t.Fatal(r, dpi, percent)
				}
			}
		}
	}
	a.Scale = 140
	if panelPixels(panelReserveWidth, a.scaledDPI(192, 600)) > 600 {
		t.Fatal("panel not contained on narrow monitor")
	}
}
