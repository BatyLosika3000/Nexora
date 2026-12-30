package main

import "math"

// A top-attached surface: concave shoulders meet the screen edge at a
// horizontal tangent, then the sides flow into convex lower corners.
// Geometry and hit testing use the same logical coordinates.
type noticeContour struct{ w, h, flare, r, neck, top float64 }

func newNoticeContour(w, h float64) noticeContour {
	w, h = max(0, w), max(0, h)
	// The dot has a rounder lower edge; interpolating this radius avoids
	// a corner jump during the card-to-dot morph.
	// Broad, tangent shoulders and a deeper lower radius in the MD3 style.
	t := smoothStep((w - 50) / 170)
	r := min(w/2, h*.57, 16+12*t)
	flare := min(9+20*t, h*.51, max(0, h-r))

	return noticeContour{w: w, h: h, flare: flare, r: r}
}
func (c noticeContour) halfWidth(y float64) float64 {
	if y < 0 || y >= c.h || c.w <= 0 {
		return 0
	}
	half := c.w / 2
	if c.neck > 0 {
		half -= max(0, half-12) * c.neck * (1 - smoothStep((y/c.h-.12)/.40))
	}
	if y < c.top {
		dy := c.top - y
		return max(0, half-c.top+math.Sqrt(max(0, c.top*c.top-dy*dy)))
	}
	if c.flare > 0 && y < c.flare {
		dy := c.flare - y
		return half + c.flare - math.Sqrt(max(0, c.flare*c.flare-dy*dy))
	}
	if c.r > 0 && y > c.h-c.r {
		dy := y - (c.h - c.r)
		return max(0, half-c.r+math.Sqrt(max(0, c.r*c.r-dy*dy)))
	}
	return half
}
func (c noticeContour) hit(dx, y, padding float64) bool {
	if c.w <= 0 || c.h <= 0 || y < -padding || y > c.h+padding {
		return false
	}
	q := max(0, min(c.h-1e-6, y))
	return math.Abs(dx) <= c.halfWidth(q)+padding
}

// Analytic horizontal pixel coverage with 16 vertical subpixel samples.
// Result is premultiplied and identical at fractional DPI scales.
func (b edgeBuffer) attached(mid float64, c noticeContour, color uint32, opacity float64) {
	b.attachedMaterial(mid, c, color, opacity, 0, 0)
}
func (b edgeBuffer) attachedMaterial(mid float64, c noticeContour, color uint32, opacity, rim, tint float64) {
	b.paintDock(mid, c, color, opacity, rim, tint, panelAppearance{})
}
func (b edgeBuffer) paintDock(mid float64, c noticeContour, color uint32, opacity, rim, tint float64, a panelAppearance) {
	if c.h <= 0 || c.w <= 0 || opacity <= 0 {
		return
	}
	s := b.scale
	const samples = 16
	center := mid * s
	for y := 0; y < min(b.h, int(math.Ceil(c.h*s))); y++ {
		coverage := min(1., c.h*s-float64(y))
		cy := (float64(y) + coverage*.5) / s
		row := a.lightRow(materialRow(color, tint, cy/c.h), cy/c.h)
		strength := rim * smoothStep(cy/8)
		if c.top > 0 {
			strength = rim
		}
		var widths [samples]float64
		inner, outer := math.Inf(1), 0.
		for k := range widths {
			hw := c.halfWidth((float64(y)+coverage*(float64(k)+.5)/samples)/s) * s
			widths[k] = hw
			inner = min(inner, hw)
			outer = max(outer, hw)
		}
		side := c.halfWidth(cy)
		for x := max(0, int(math.Floor(center-outer))); x < min(b.w, int(math.Ceil(center+outer))); x++ {
			dx := math.Abs(float64(x) + .5 - center)
			a := coverage
			if dx+.5 > inner {
				sum := 0.
				for _, hw := range widths {
					sum += max(0, min(dx+.5, hw)-max(dx-.5, -hw))
				}
				a *= sum / samples
			}
			col := row
			// Measure the highlight from the actual circular arcs, not integer scanline bounds.
			if strength > 0 && (c.top > 0 && cy < c.top || c.h-cy < 2 || side-dx/s < 3 || cy > c.h-c.r && dx/s > c.w/2-c.r) {
				d := min(c.h-cy, side-dx/s)
				if c.neck == 0 {
					if cy < c.top {
						d = min(d, c.top-math.Hypot(max(0, dx/s-c.w/2+c.top), cy-c.top))
					} else if cy < c.flare {
						d = min(c.h-cy, math.Hypot(c.w/2+c.flare-dx/s, c.flare-cy)-c.flare)
					} else if cy > c.h-c.r && dx/s > c.w/2-c.r {
						d = c.r - math.Hypot(dx/s-c.w/2+c.r, cy-c.h+c.r)
					}
				}
				col = edgeTint(row, 0xffffff, strength*(1-smoothStep(max(0, d)/1.4)))
			}
			b.blend(y*b.w+x, col, opacity*a)
		}
	}
}
