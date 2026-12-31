package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
)

// A real font's percent sign has two enclosed counters, unlike two filled dots.
// This also catches alpha compositing which accidentally fills interior holes.
func TestPhonePercentageCounters(t *testing.T) {
	for _, c := range []struct{ n, want int }{{0, 3}, {82, 4}, {100, 4}} {
		const w, h = 180, 80
		b := edgeBuffer{make([]uint32, w*h), w, h, 3}
		b.phoneNumber(30, 13, c.n, 0xffffff, 1)
		bg := make([]bool, w*h)
		for i, v := range b.pix {
			bg[i] = v>>24 < 100
		}
		regions := 0
		for i, on := range bg {
			if !on {
				continue
			}
			bg[i] = false
			q := []int{i}
			regions++
			for len(q) > 0 {
				j := q[len(q)-1]
				q = q[:len(q)-1]
				x, y := j%w, j/w
				for _, p := range [4]image.Point{{x - 1, y}, {x + 1, y}, {x, y - 1}, {x, y + 1}} {
					if p.X >= 0 && p.X < w && p.Y >= 0 && p.Y < h && bg[p.Y*w+p.X] {
						k := p.Y*w + p.X
						bg[k] = false
						q = append(q, k)
					}
				}
			}
		}
		if holes := regions - 1; holes != c.want {
			t.Errorf("%d%%: got %d enclosed counters, want %d", c.n, holes, c.want)
		}
	}
}

// Render through paintPhone, the same native-pixel path used by the desktop compositor.
func TestDockGlyphScaleSheet(t *testing.T) {
	path := os.Getenv("NEXORA_GLYPH_SHEET")
	if path == "" {
		t.Skip("optional rendering fixture")
	}
	out := image.NewRGBA(image.Rect(0, 0, 500, 200))
	y0 := 0
	for _, s := range []float64{.75, 1, 1.25, 1.5, 2} {
		w, h := int(235*s), int(29*s)
		b := edgeBuffer{make([]uint32, w*h), w, h, s}
		for i := range b.pix {
			b.pix[i] = 0xff17191d
		}
		a := orbitDefault()
		a.PhoneItems = "tbpzlsn"
		a.paintPhone(b, 117.5, 27, 1, samplePhone)
		for i, p := range b.pix {
			out.SetRGBA(i%w, y0+i/w, color.RGBA{byte(p >> 16), byte(p >> 8), byte(p), 255})
		}
		y0 += h + 2
	}
	f, e := os.Create(path)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	if e := png.Encode(f, out); e != nil {
		t.Fatal(e)
	}
}
