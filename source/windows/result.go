package main

import "math"

// Rounded stroke with pixel coverage evaluated in physical screen coordinates.
func (b edgeBuffer) stroke(x, y, u, v, r float64, col uint32, alpha float64) {
	s := b.scale
	x *= s
	y *= s
	u *= s
	v *= s
	r *= s
	dx, dy := u-x, v-y
	for j := max(0, int(min(y, v)-r-1)); j < min(b.h, int(max(y, v)+r+2)); j++ {
		for i := max(0, int(min(x, u)-r-1)); i < min(b.w, int(max(x, u)+r+2)); i++ {
			px, py := float64(i)+.5-x, float64(j)+.5-y
			t := min(1., max(0., (px*dx+py*dy)/max(.000001, dx*dx+dy*dy)))
			d := math.Hypot(px-t*dx, py-t*dy)
			b.blend(j*b.w+i, col, alpha*min(1., max(0., r+.5-d)))
		}
	}
}

// Transfer results use the same anchored silhouette as the unread counter.
// The progress strip flows into the glyph, then retracts into the top edge.
func (b edgeBuffer) outcome(mid, t, opacity float64, state string, light bool) {
	color := uint32(0x20d589)
	if state == "error" {
		color = 0xff5569
	}
	if state == "cancel" {
		color = 0x9ca5b8
	}
	bg := uint32(0x151b30)
	if light {
		bg = 0xf7f6fd
		if state == "done" {
			color = 0x087c54
		}
		if state == "error" {
			color = 0xc23450
		}
		if state == "cancel" {
			color = 0x62697c
		}
	}
	q := smoothStep(t / .36)
	bounce := 2.5 * math.Sin(math.Pi*smoothStep((t-.18)/.42))
	w := 150 + (noticeBadgeWidth-150)*q
	h := (8 + (noticeBadgeHeight-8)*q + bounce) * opacity
	c := newNoticeContour(w*math.Sqrt(max(0, opacity)), h)
	b.attached(mid, c, edgeTint(bg, color, .10*q), opacity)
	y := h/2 + 1
	fade := opacity * smoothStep((t-.12)/.26) * smoothStep((h-15)/10)
	if fade <= 0 {
		return
	}
	line := func(x1, y1, x2, y2, part float64) {
		q := zoneEase(part)
		b.stroke(mid+x1, y+y1, mid+x1+(x2-x1)*q, y+y1+(y2-y1)*q, 2.2, color, fade)
	}
	a, c2 := (t-.15)/.16, (t-.29)/.22
	switch state {
	case "done":
		line(-7, 0, -2, 5, a)
		line(-2, 5, 8, -5.5, c2)
	case "error":
		line(-5.4, -5.4, 5.4, 5.4, a)
		line(5.4, -5.4, -5.4, 5.4, c2)
	case "cancel":
		line(-6, 0, 6, 0, a)
	}
}

// Morph the progress segment itself into the path of a result glyph.
func outcomeGlyph(b edgeBuffer, x, y, q float64, color uint32, alpha float64, failed, cancelled bool) {
	q = max(0, min(1, q))
	mix := func(a, c float64) float64 { return a + (c-a)*q }
	if cancelled {
		b.stroke(x-mix(16, 7), y, x+mix(16, 7), y, 3, color, alpha)
		return
	}
	if failed {
		b.stroke(x-mix(16, 6), y+mix(0, -6), x+mix(16, 6), y+mix(0, 6), 2.6, color, alpha)
		b.stroke(x-6, y+6, x+6, y-6, 2.6, color, alpha*q)
		return
	}
	b.strokePath([]edgePoint{{x + mix(-17, -9), y + mix(0, 0)}, {x + mix(0, -3), y + mix(0, 6)}, {x + mix(17, 10), y + mix(0, -8)}}, mix(4, 3), color, alpha)
}

// Start at the preceding progress track, shrink, translate, and bend into the
// destination glyph while the attached silhouette retargets.
func transferGlyph(b edgeBuffer, sx, sy, width, dx, dy, q float64, tint uint32, alpha float64, failed, cancelled bool) {
	transferGlyphAccent(b, sx, sy, width, dx, dy, q, islandAccent, tint, alpha, failed, cancelled)
}
func transferGlyphAccent(b edgeBuffer, sx, sy, width, dx, dy, q float64, accent, tint uint32, alpha float64, failed, cancelled bool) {
	q = max(0, min(1, q))
	mix := func(a, c float64) float64 { return a + (c-a)*q }
	x, y := mix(sx, dx), mix(sy, dy)
	color := edgeTint(accent, tint, q)
	if cancelled {
		b.stroke(x-mix(width/2, 7), y, x+mix(width/2, 7), y, mix(4.5, 3), color, alpha)
		return
	}
	if failed {
		b.stroke(x-mix(width/2, 6), y-6*q, x+mix(width/2, 6), y+6*q, mix(4.5, 2.6), color, alpha)
		b.stroke(x-6, y+6, x+6, y-6, 2.6, color, alpha*q)
		return
	}
	b.strokePath([]edgePoint{{x + mix(-width/2, -9), y}, {x - 3*q, y + 6*q}, {x + mix(width/2, 10), y - 8*q}}, mix(9, 6), color, alpha)
}
