package main

import (
	"math"
	"testing"
)

func luminance(c uint32) float64 {
	var out float64
	for i, k := range []float64{.2126, .7152, .0722} {
		v := float64((c>>uint(16-i*8))&255) / 255
		if v <= .04045 {
			v /= 12.92
		} else {
			v = math.Pow((v+.055)/1.055, 2.4)
		}
		out += k * v
	}
	return out
}
func contrast(a, b uint32) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + .05) / (min(x, y) + .05)
}
func TestMD3PaletteContrast(t *testing.T) {
	for _, pair := range [][2]uint32{{mdText, mdBase}, {mdText, mdSurface}, {mdMuted, mdSurface}, {mdMuted, mdField}, {mdPrimary, mdSurface}, {mdOnSelected, mdSelected}, {mdOnPrimary, mdPrimary}, {mdSuccess, mdRaised}} {
		if contrast(pair[0], pair[1]) < 4.5 {
			t.Fatalf("contrast %x %x: %f", pair[0], pair[1], contrast(pair[0], pair[1]))
		}
	}
	for _, role := range []string{"primary", "outlined", "tonal", "danger"} {
		for _, state := range [][2]bool{{false, false}, {true, false}, {true, true}} {
			bg, fg, _ := mdButtonColors(role, mdSurface, true, state[0], state[1])
			if contrast(bg, fg) < 4.5 {
				t.Fatalf("button %s state %v contrast %.2f", role, state, contrast(bg, fg))
			}
		}
		bg, fg, _ := mdButtonColors(role, mdSurface, false, true, true)
		if bg != mdDisabledBg || fg != mdDisabled {
			t.Fatal("disabled hover")
		}
	}
}
