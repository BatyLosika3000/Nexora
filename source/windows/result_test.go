package main

import "testing"

func TestTransferGlyphs(t *testing.T) {
	for _, s := range []float64{1, 1.25, 1.5, 2, 3} {
		for _, state := range []string{"done", "error", "cancel"} {
			w, h := int(240*s), int(56*s)
			b := edgeBuffer{make([]uint32, w*h), w, h, s}
			for _, at := range []float64{0, .05, .22, .38, .55, 2} {
				clear(b.pix)
				b.outcome(120, at, 1, state, false)
				var green, red int
				for i, p := range b.pix {
					a, r, g, blue := p>>24, (p>>16)&255, (p>>8)&255, p&255
					if max(r, g, blue) > a {
						t.Fatal("alpha")
					}
					if at >= .55 && i >= len(b.pix)-w && p != 0 {
						t.Fatal("clipped")
					}
					if g > 170 && r < 100 {
						green++
					}
					if r > 200 && g < 150 {
						red++
					}
				}
				if at >= .55 && b.pix[w/2]>>24 != 255 {
					t.Fatal("detached result", state, s)
				}
				if at >= .55 && ((state == "done") != (green > 0) || (state == "error") != (red > 0)) {
					t.Fatal(state, s)
				}
			}
		}
	}
}
