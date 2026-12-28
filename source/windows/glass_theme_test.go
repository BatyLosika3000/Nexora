package main

import (
	"math"
	"testing"
	"time"
)

func TestGlassPresets(t *testing.T) {
	base := defaultPanelAppearance()
	base.Scale = 85
	base.Position = 23
	base.Monitor = "DISPLAY2"
	for _, p := range glassPresets {
		a := applyPreset(base, p.name)
		if a.Scale != base.Scale || a.Position != base.Position || a.Monitor != base.Monitor {
			t.Fatal("geometry modified", p.name)
		}
		if contrast(a.Background, a.Text) < 4.5 || contrast(a.Background, a.Accent) < 4.5 {
			t.Fatal("contrast", p.name)
		}
		for _, s := range []float64{.8, 1, 1.5, 2} {
			w, h := int(500*s), int(180*s)
			mid := 250.
			b := edgeBuffer{make([]uint32, w*h), w, h, s}
			mask := edgeBuffer{make([]uint32, w*h), w, h, s}
			c := a.contour(398, 78)
			a.paintSurface(b, mid, c, a.Background, 1, true)
			mask.attached(mid, c, 0xffffff, 1)
			for i, p := range b.pix {
				if p>>24 != mask.pix[i]>>24 {
					t.Fatal("material changed silhouette", a.Theme, s, i)
				}
			}
		}
	}
	a := upgradePanelAppearance(base, true)
	if a.Theme != "Smoke" || a.Scale != base.Scale {
		t.Fatal(a)
	}
	base.Background = 0x112233
	if upgradePanelAppearance(base, true) != base {
		t.Fatal("custom override")
	}
}
func TestDampedMotion(t *testing.T) {
	now := time.Unix(1, 0)
	var m islandMotion
	target := playerFrame(false)
	m.retarget(now, target, time.Second, false)
	f, _ := m.sample(now.Add(500 * time.Millisecond))
	if f.W < target.W*.75 || f.W > target.W {
		t.Fatal("settling", f)
	}
	last := 0.
	for i := 0; i <= 1000; i++ {
		f, _ := m.sample(now.Add(time.Duration(i) * time.Millisecond))
		if f.W+1e-8 < last || f.W > target.W+1e-8 || math.IsNaN(f.W) {
			t.Fatal(i, f)
		}
		last = f.W
	}
}

func TestGlassTopSeamAndSharedMaterial(t *testing.T) {
	for _, preset := range glassPresets {
		a := applyPreset(defaultPanelAppearance(), preset.name)
		for _, s := range []float64{.8, 1, 1.25, 2} {
			w, h := int(500*s), int(180*s)
			c := a.contour(398, 78)
			b := edgeBuffer{make([]uint32, w*h), w, h, s}
			a.paintSurface(b, 250, c, a.Background, 1, true)
			for y := 0; y < int(65*s); y++ {
				got := b.pix[y*w+w/2]
				want := a.materialColor((float64(y) + .5) / (c.h * s))
				if got != 0xff000000|want {
					t.Fatalf("material seam %s %f row %d: %x %x", preset.name, s, y, got, want)
				}
			}
		}
	}
}
