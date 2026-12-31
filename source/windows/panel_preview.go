package main

import (
	"image"
	"image/color"
)

// Render the same antialiased contour and palette used by the real panel
// into an illustrative desktop scene; no real phone data in preview.
func panelPreview(a panelAppearance, w, h, mode int) image.Image {
	w = max(1, w)
	h = max(1, h)
	bg := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := edgeTint(0x171b2d, 0x656382, float64(x+y)/float64(w+h))
			bg.SetRGBA(x, y, color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255})
		}
	}
	a = a.forMode(mode)
	scale := float64(a.Scale) / 100 * .70
	frame := a.exampleFrame(mode)
	cw, ch := frame.W, frame.H
	scale = min(scale, float64(w)/panelReserveWidth, float64(max(1, h-a.Offset/2-3))/ch)
	b := edgeBuffer{make([]uint32, w*h), w, h, scale}
	reserve := panelReserveWidth * scale
	mid := float64(a.center(0, int32(w), int32(reserve))) / scale
	c := a.contour(cw, ch)
	if mode != 0 || a.PhoneItems != "" {
		a.paintSurface(b, mid, c, a.Background, 1, true)
	}
	a.mark(b, mid, ch, 1)
	switch mode {
	case 0:
		a.paintPhone(b, mid, ch, 1, samplePhone)
	case 4, 5:
		if mode == 5 {
			b.box(mid-140, 49, 58, 58, 12, a.button(), 1)
			b.box(mid+18, 33, 180, 8, 4, a.Text, 1)
			b.box(mid+1, 51, 146, 5, 2.5, a.muted(), 1)
			b.box(mid+8, 87, 280, 5, 2.5, a.raised(), 1)
			b.box(mid-74, 87, 115, 5, 2.5, a.Accent, 1)
			for i, k := range []string{"prev", "pause", "next"} {
				playerGlyph(b, k, mid-106+56*float64(i-1), 132, a.Text, 1)
			}
		} else {
			for i, k := range []string{"prev", "pause", "next"} {
				playerGlyph(b, k, mid+48*float64(i-1), 32, a.Text, 1)
			}
		}
	case 2:
		left := mid - cw/2
		b.box(left+76, 23, 110, 7, 3.5, a.Text, 1)
		b.box(mid+cw/2-66, 23, 88, 24, 12, a.button(), 1)
		for i := 0; i < 2; i++ {
			y := 52. + float64(i)*45
			b.box(mid, y, cw-30, 39, 12, a.raised(), 1)
			b.box(left+39, y, 24, 24, 8, a.Accent, 1)
			b.box(left+110, y-5, 95, 6, 3, a.Text, 1)
			b.box(left+126, y+7, 127, 4, 2, a.muted(), 1)
			b.box(mid+cw/2-38, y, 26, 26, 9, a.button(), 1)
		}
	case 3:
		b.box(mid-174, 40, 36, 36, 11, a.button(), 1)
		b.box(mid-174, 40, 12, 16, 4, a.Accent, 1)
		b.box(mid-45, 24, 156, 6, 3, a.Text, 1)
		b.box(mid+111, 24, 28, 6, 3, a.Text, 1)
		b.box(mid-4, 49, 275, 9, 4.5, a.button(), 1)
		b.box(mid-4-275*.14, 49, 275*.72, 9, 4.5, a.Accent, 1)
		b.box(mid+178, 40, 30, 30, 11, a.button(), 1)
	default:
		b.box(mid-164, 40, 34, 34, 11, a.button(), 1)
		b.box(mid-164, 40, 12, 12, 6, a.Accent, 1)
		b.box(mid-49, 31, 154, 6, 3, a.Text, 1)
		b.box(mid-22, 48, 208, 5, 2.5, a.muted(), 1)
		if a.Floating {
			b.box(mid+160, 36, 38, 38, 19, a.button(), 1)
			playerGlyph(b, "reply", mid+160, 36, a.Accent, 1)
		} else {
			b.box(mid+148, 40, 65, 28, 14, a.button(), 1)
			b.box(mid+148, 40, 34, 5, 2.5, a.Accent, 1)
		}
	}
	if mode != 0 || a.PhoneItems != "" {
		a.halo(b, mid, 0, c, 1)
	}
	dy := a.Offset / 2
	for y := 0; y < h-dy; y++ {
		for x := 0; x < w; x++ {
			p := b.pix[y*w+x]
			alpha := float64(p>>24) / 255 * float64(a.Opacity) / 100
			base := bg.RGBAAt(x, y+dy)
			mix := func(v uint32, old uint8) uint8 {
				return uint8(min(255, float64(v)*float64(a.Opacity)/100+float64(old)*(1-alpha)+.5))
			}
			bg.SetRGBA(x, y+dy, color.RGBA{mix(p>>16&255, base.R), mix(p>>8&255, base.G), mix(p&255, base.B), 255})
		}
	}
	return bg
}

func sampleFrame(mode int) islandFrame {
	switch mode {
	case 0:
		return panelCompactFrame(0, 0, true)
	case 2:
		return islandFrame{W: popupWidth, H: 146, Card: 1}
	case 3:
		return transferFrame()
	case 4, 5:
		return playerFrame(mode == 4)
	}
	return islandFrame{W: 398, H: 78, Card: 1}
}
