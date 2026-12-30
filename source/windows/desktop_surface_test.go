package main

import "testing"

func TestDesktopSurfacesAtDifferentScales(t *testing.T) {
	const parent, base, accent = 0x141923, 0x293345, 0x99ccff
	for _, scale := range []float64{.8, 1, 1.25, 1.5, 2} {
		w, h := int(180*scale), int(48*scale)
		b := edgeBuffer{make([]uint32, w*h), w, h, scale}
		for _, role := range []string{"page", "card", "field", "status"} {
			b.desktopSurface(role, parent, base, accent)
			mid := h/2*w + w/2
			if b.pix[0] != 0xff000000|parent || b.pix[w*h-1] != b.pix[0] || b.pix[mid] != 0xff000000|base {
				t.Fatalf("%s at %g: corners or center do not match surroundings", role, scale)
			}
			for i, p := range b.pix {
				if p>>24 != 255 || p != b.pix[i/w*w+w-1-i%w] {
					t.Fatalf("%s at %g: invalid pixel %d", role, scale, i)
				}
			}
			if role == "card" && b.pix[int(4*scale)*w+w/2] == b.pix[mid] {
				t.Fatal("missing top gradient")
			}
			b.primaryWash(base, accent)
			if b.pix[mid-w/4] == b.pix[mid+w/4] || b.pix[0] != 0xff000000|parent {
				t.Fatal("button gradient or mask")
			}
		}
	}
}
