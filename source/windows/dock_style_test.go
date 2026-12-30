package main

import (
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestDockDraftRoundTrip(t *testing.T) {
	a := orbitDefault()
	a.MarkCustom = true
	a.MarkWidth = 34
	a.MarkHeight = 5
	a.MarkColor = 0x75edab
	a.GlowColor = 0xfeb698
	a.Lift = -8
	a.ShadowColor = 0x442235
	path := filepath.Join(t.TempDir(), "dock.json")
	if err := writePanelAppearance(path, a); err != nil {
		t.Fatal(err)
	}
	if got := readPanelAppearance(path); got != a {
		t.Fatal("did not preserve effects", got)
	}
	raw, _ := json.Marshal(a)
	if got, err := decodePanelDraft(string(raw)); err != nil || got != a {
		t.Fatal("editor", got, err)
	}
	if applyPreset(a, "Ink").dockStyle != a.dockStyle {
		t.Fatal("palette reset overrides")
	}
	var edit panelEditSession
	edit.begin(a)
	if got, ok := edit.finish(false, defaultPanelAppearance()); !ok || got != a {
		t.Fatal("lost effects on cancel")
	}
	for _, bad := range []dockStyle{{Glass: 101}, {Shine: -1}, {Tint: 200}, {Rim: -12}, {Light: 101}, {Glow: 256}, {GlowColor: 0xffffff00}, {MarkWidth: 493}, {Shadow: 102}, {Softness: 50}, {Lift: -12}, {MarkHeight: 10}} {
		a.dockStyle = bad
		raw, _ = json.Marshal(a)
		if _, err := decodePanelDraft(string(raw)); err == nil {
			t.Fatal("bad style accepted", bad)
		}
	}
}
func TestDockStates(t *testing.T) {
	a := orbitDefault()
	for _, floating := range []bool{false, true} {
		a.Floating = floating
		for _, s := range []float64{.8, 1, 1.25, 1.5, 2} {
			for _, size := range [][2]float64{{36, 7}, {164, 58}, {398, 78}, {416, 164}, {426, 80}, {448, 288}} {
				c := a.flowContour(size[0], size[1], 1)
				w, h := int(560*s), int(370*s)
				b := edgeBuffer{make([]uint32, w*h), w, h, s}
				a.halo(b, 280, 0, c, 1)
				hasShadow := false
				for i, v := range b.pix {
					if v == 0 {
						continue
					}
					hasShadow = true
					if c.hit((float64(i%w)+.5)/s-280, (float64(i/w)+.5)/s, 0) {
						t.Fatal("shadow inside panel", s, i)
					}
				}
				if hasShadow != (size[1] > 8) {
					t.Fatal("footprint", size)
				}
				a.paintSurface(b, 280, c, a.Background, 1, true)
				for _, pix := range b.pix {
					for k := uint(0); k <= 16; k += 8 {
						if pix>>k&255 > pix>>24 {
							t.Fatal("non-premultiplied pixel", pix)
						}
					}
				}
				f := makeGPUFrame(w, h, s, c, a.Background, a, 1, 1)
				for i, v := range f.Colors {
					if v != a.materialColor(float64(i)/4) {
						t.Fatal("inconsistent material", i)
					}
				}
			}
		}
	}
	if path := os.Getenv("DOCK_SAMPLE"); path != "" {
		a := orbitDefault()
		a.Glass = 78
		a.Shine = 72
		a.Rim = 56
		a.Tint = 43
		a.Light = 26
		a.Shadow = 51
		a.Softness = 21
		a.Lift = 6
		a.Glow = 17
		a.Opacity = 89
		a.GlowColor = a.Accent
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err = png.Encode(f, panelPreview(a, 640, 174, 5)); err != nil {
			t.Fatal(err)
		}
	}
}
func BenchmarkDockEffects(b *testing.B) {
	a := orbitDefault()
	c := a.flowContour(416, 164, 1)
	for _, k := range []float64{1, 1.5, 2} {
		w, h := int(560*k), int(230*k)
		buf := edgeBuffer{make([]uint32, w*h), w, h, k}
		b.Run(fmt.Sprintf("%.0f%%", k*100), func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				clear(buf.pix)
				a.halo(buf, 280, 0, c, 1)
				a.optics(buf, 280, c, 1)
			}
		})
	}
}
