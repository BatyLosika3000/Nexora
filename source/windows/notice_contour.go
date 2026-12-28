package main

import "math"

// A top-attached surface: concave shoulders meet the screen edge at a
// horizontal tangent, then the sides flow into convex lower corners.
// Geometry and hit testing use the same logical coordinates.
type noticeContour struct{ w, h, flare, r, neck float64 }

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

// Analytic horizontal pixel coverage with four vertical subpixel samples.
// Result is premultiplied and identical at fractional DPI scales.
func (b edgeBuffer) attached(mid float64, c noticeContour, color uint32, opacity float64) {
	b.attachedMaterial(mid, c, color, opacity, 0, 0)
}
func (b edgeBuffer) attachedMaterial(mid float64, c noticeContour, color uint32, opacity, rim, tint float64) {
	if c.h <= 0 || c.w <= 0 || opacity <= 0 {
		return
	}
	s := b.scale
	half := c.w/2 + c.flare
	for y := 0; y < min(b.h, int(math.Ceil(c.h*s))); y++ {
		var lo, hi [4]float64
		rowColor := materialRow(color, tint, (float64(y)+.5)/max(1., c.h*s))
		// Fade the glass edge into the screen, never draw a horizontal top rim.
		rimStrength := rim * smoothStep(float64(y)/max(1, 8*s))
		rimColor := edgeTint(rowColor, 0xffffff, rimStrength)
		bottomDistance := c.h*s - float64(y) - .5
		for k := range lo {
			yy := (float64(y) + (float64(k)+.5)/4) / s
			if yy >= c.h {
				lo[k], hi[k] = 0, 0
				continue
			}
			hw := c.halfWidth(yy)
			lo[k] = (mid - hw) * s
			hi[k] = (mid + hw) * s
		}
		// Interior columns have full coverage at all four samples.
		// Avoid repeating four overlap calculations per opaque pixel.
		innerL, innerR := int(math.Ceil(max(lo[0], lo[1], lo[2], lo[3]))), int(math.Floor(min(hi[0], hi[1], hi[2], hi[3])))
		for x := max(0, int(math.Floor((mid-half)*s))); x < min(b.w, int(math.Ceil((mid+half)*s))); x++ {
			if x >= innerL && x < innerR {
				col := rowColor
				if rimStrength > 0 {
					dist := min(bottomDistance, min(float64(x-innerL)+.5, float64(innerR-x)-.5))
					col = edgeTint(rowColor, 0xffffff, rimStrength*max(0, 1-dist/max(1., 2*s)))
				}
				b.blend(y*b.w+x, col, opacity)
				continue
			}
			a := 0.
			for k := range lo {
				a += max(0, min(float64(x+1), hi[k])-max(float64(x), lo[k]))
			}
			b.blend(y*b.w+x, rimColor, opacity*a/4)
		}
	}
}
