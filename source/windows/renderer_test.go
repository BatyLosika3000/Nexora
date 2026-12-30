package main

import (
	"math"
	"testing"
	"unsafe"
)

func BenchmarkSurface(b *testing.B) {
	for _, test := range []struct {
		name    string
		w, h, s float64
	}{{"mini80", 112, 42, .8}, {"player100", 416, 164, 1}, {"player150", 416, 164, 1.5}} {
		b.Run(test.name, func(b *testing.B) {
			a := applyPreset(defaultPanelAppearance(), "Smoke")
			w, h := int(496*test.s), int(184*test.s)
			buf := edgeBuffer{make([]uint32, w*h), w, h, test.s}
			mask := edgeBuffer{make([]uint32, w*h), w, h, test.s}
			c := a.flowContour(test.w, test.h, .7)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				clear(buf.pix)
				clear(mask.pix)
				a.paintSurface(buf, 248, c, a.Background, 1, true)
				mask.attached(248, c, 0xffffff, 1)
			}
		})
	}
}

func TestGPUFrame(t *testing.T) {
	if unsafe.Sizeof(gpuFrame{}) != 1600 || unsafe.Offsetof(gpuFrame{}.Points) != 48 {
		t.Fatal("C++ frame ABI")
	}
	a := applyPreset(defaultPanelAppearance(), "Smoke")
	for _, s := range []float64{.8, 1, 1.25, 1.5, 2} {
		for _, q := range []float64{0, .1, .4, .7, 1} {
			c := a.flowContour(112+304*q, 42+122*q, q)
			w, h := int(496*s), int(184*s)
			f := makeGPUFrame(w, h, s, c, a.Background, a, 1, .5)
			if f.Opacity != .465 || f.Height != float32(c.h*s) || f.Colors[2] != a.materialColor(.5) {
				t.Fatal(f.Opacity)
			}
			bands := outerBands(w, h, s, c)
			y := int32(0)
			for _, band := range bands {
				if band.top != y || band.left+band.right != int32(w) || band.bottom <= y {
					t.Fatal(band)
				}
				for ; y < band.bottom; y++ {
					for k := 0; k < 8; k++ {
						r := c.halfWidth((float64(y)+float64(k)/8)/s) * s
						if r > float64(w)/2-float64(band.left) {
							t.Fatal("clipped", s, q, y)
						}
					}
				}
			}
			if y != int32(math.Ceil(c.h*s)) {
				t.Fatal(y)
			}
			for i := 0; i <= 96; i++ {
				l, r := f.Points[193-i], f.Points[i]
				if math.Abs(float64(l[0]+r[0])-float64(w)) > .001 || l[1] != r[1] || i > 0 && r[1] < f.Points[i-1][1] {
					t.Fatal("invalid silhouette")
				}
			}
		}
	}
}
func TestRendererFallback(t *testing.T) {
	b := edgeBuffer{[]uint32{0xff0000ff}, 1, 1, 1}
	b.over(0, 0x80800000)
	if b.pix[0] != 0xff80007f {
		t.Fatalf("%x", b.pix[0])
	}
}
