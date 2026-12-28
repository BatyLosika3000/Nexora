package main

import (
	"math"
	"testing"
)

func TestEdgeAlpha(t *testing.T) {
	for _, s := range []float64{1, 1.25, 1.5, 2} {
		w, h := int(480*s), int(108*s)
		b := edgeBuffer{make([]uint32, w*h), w, h, s}
		for frame := 0; frame <= 60; frame++ {
			clear(b.pix)
			x := float64(frame) / 60
			lift, size, _ := edgeFlight(x)
			b.sheet(240.25, 39-46*lift, 44*size, false, 0x55ccff, 1-zoneEase((x-.70)/.30))
			half, visible := 0, 0
			for _, p := range b.pix {
				a := p >> 24
				if p&255 > a || p>>8&255 > a || p>>16&255 > a {
					t.Fatal("invalid alpha")
				}
				if a > 0 {
					visible++
					if a < 255 {
						half++
					}
				}
			}
			if frame == 0 && (half == 0 || visible == 0) {
				t.Fatal("missing antialiasing")
			}
			if frame >= 52 && visible != 0 {
				t.Fatal("flight clipped", frame, visible)
			}
		}
		clear(b.pix)
		b.strip(240, 1, 1, 1, true, .5, 0, 0)
		row := int(6*s)*w + w/2
		if b.pix[row-int(40*s)]>>24 != 255 || b.pix[row+int(40*s)]>>24 >= 200 || b.pix[int(18*s)*w+w/2] != 0 {
			t.Fatal("strip fill", s)
		}
		clear(b.pix)
		b.strip(240, 1, 1, 1, true, -1, math.Pi/2, 0)
		if b.pix[row]>>24 <= b.pix[row+int(60*s)]>>24 {
			t.Fatal("waiting")
		}
		clear(b.pix)
		b.strip(240, 1, 1, 1, true, 1, 0, 0)
		full := append([]uint32(nil), b.pix...)
		clear(b.pix)
		b.handle(240, 1, 1, 1, true)
		for i, v := range full {
			if b.pix[i] != v {
				t.Fatal("hover mismatch", s, i)
			}
		}

	}
}
func TestSubpixel(t *testing.T) {
	b := edgeBuffer{make([]uint32, 100*100), 100, 100, 1}
	center := func(x float64) float64 {
		clear(b.pix)
		b.box(x, 50, 24, 24, 6, 0xffffff, 1)
		var sum, weight float64
		for i, v := range b.pix {
			sum += float64(i%100) * float64(v>>24)
			weight += float64(v >> 24)
		}
		return sum / weight
	}
	if d := center(50.25) - center(50); math.Abs(d-.25) > .02 {
		t.Fatal(d)
	}
}

func TestCompactHandle(t *testing.T) {
	for _, dpi := range []int{96, 120, 144, 192} {
		s := float64(dpi) / 96
		if !edgeNear(0, 0, dpi) || !edgeNear(int32(129*s), int32(55*s), dpi) || edgeNear(0, int32(56*s), dpi) || edgeNear(-int32(132*s), 0, dpi) || edgeNear(0, -1, dpi) {
			t.Fatal(dpi)
		}
		for _, hover := range []float64{0, 1} {
			w, h := int(240*s), int(76*s)
			b := edgeBuffer{make([]uint32, w*h), w, h, s}
			b.handle(120, 1, hover, 1, true)
			n := 0
			for _, p := range b.pix[int(5*s)*w : int(5*s)*w+w] {
				if p>>24 >= 128 {
					n++
				}
			}
			if math.Abs(float64(n)-(144+28*hover)*s) > 1 || b.pix[w/2] == 0 || b.pix[0] != 0 {
				t.Fatal(dpi, n)
			}
		}
	}
}

func TestTransportBadge(t *testing.T) {
	for _, s := range []float64{1, 1.25, 1.5, 2} {
		w, h := int(240*s), int(24*s)
		b := edgeBuffer{make([]uint32, w*h), w, h, s}
		b.transportBadge(221, 11, transportUnknown, false, 1)
		for _, p := range b.pix {
			if p != 0 {
				t.Fatal("unknown channel drawn")
			}
		}
		b.transportBadge(221, 11, transportBluetooth, false, 1)
		bt := append([]uint32(nil), b.pix...)
		clear(b.pix)
		b.transportBadge(221, 11, transportWiFi, false, 1)
		diff, n := 0, 0
		for i, p := range b.pix {
			if p != bt[i] {
				diff++
			}
			if p != 0 {
				n++
				if i%w < int(209*s) || i/w >= int(23*s) {
					t.Fatal("badge outside reserved area", s, i)
				}
			}
			a := p >> 24
			if p&255 > a || p>>8&255 > a || p>>16&255 > a {
				t.Fatal("invalid alpha")
			}
		}
		if n == 0 || diff < 8 {
			t.Fatal("missing or identical symbols", s, diff)
		}
	}
}
