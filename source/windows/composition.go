package main

import "math"

// Values are device pixels. Keep layout in sync with graphics/panel.cpp.
type gpuFrame struct {
	W, H                                    uint32
	Height, Opacity, Background, Rim, Scale float32
	Colors                                  [5]uint32
	Points                                  [194][2]float32
}

func makeGPUFrame(w, h int, s float64, c noticeContour, col uint32, a panelAppearance, bg, alpha float64) gpuFrame {
	m := a.material()
	f := gpuFrame{W: uint32(w), H: uint32(h), Height: float32(c.h * s), Opacity: float32(max(0, min(1, alpha)) * float64(a.Opacity) / 100), Background: float32(bg), Rim: float32(m.rim), Scale: float32(s)}
	for i := range f.Colors {
		t := float64(i) / 4
		f.Colors[i] = a.lightRow(materialRow(col, m.tint, t), t)
	}
	// Concentrate samples at horizontal tangents. Mirroring keeps both sides identical.
	for i := 0; i <= 96; i++ {
		y := c.h * .5 * (1 - math.Cos(math.Pi*float64(i)/96))
		r := c.halfWidth(min(y, math.Nextafter(c.h, 0))) * s
		f.Points[i] = [2]float32{float32(float64(w)/2 + r), float32(y * s)}
		f.Points[193-i] = [2]float32{float32(float64(w)/2 - r), float32(y * s)}
	}
	return f
}

// A conservative input region excludes empty corners. The GPU alone draws the edge.
func outerBands(w, h int, s float64, c noticeContour) []popupBand {
	var bands []popupBand
	for y := 0; y < min(h, int(math.Ceil(c.h*s))); y++ {
		r := max(c.halfWidth(float64(y)/s), c.halfWidth(min(math.Nextafter(c.h, 0), float64(y+1)/s))) * s
		left := int32(max(0, math.Floor(float64(w)/2-r-.5)))
		if n := len(bands); n > 0 && bands[n-1].left == left {
			bands[n-1].bottom++
			continue
		}
		bands = append(bands, popupBand{left, int32(y), int32(w) - left, int32(y + 1)})
	}
	return bands
}

func (b edgeBuffer) over(i int, src uint32) {
	inv := 255 - (src >> 24)
	if inv == 255 {
		return
	}
	dst := b.pix[i]
	for k := uint(0); k <= 24; k += 8 {
		src += (((dst>>k&255)*inv + 127) / 255) << k
	}
	b.pix[i] = src
}
