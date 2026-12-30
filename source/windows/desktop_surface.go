package main

import "math"

// Keep the center solid so text, native fields and the parent paint in
// exactly the same tone. Only the rim and the top light use a gradient.
func (b edgeBuffer) desktopSurface(role string, parent, base, accent uint32) {
	radius := map[string]float64{"page": 21, "card": 18, "status": 18, "field": 12}[role]
	r := min(radius*b.scale, float64(min(b.w, b.h))/2)
	for y := 0; y < b.h; y++ {
		dy := max(0., r-float64(min(y, b.h-1-y))-.5)
		light := 1 - smoothStep((float64(y)+.5)/(15*b.scale))
		tint := .12
		if role == "field" || role == "status" {
			tint = 0
		}
		rim := edgeTint(base, accent, .15+.17*light)
		fill := edgeTint(base, accent, light*tint)
		row := b.pix[y*b.w : (y+1)*b.w]
		for x := range row {
			edge := float64(min(x, b.w-1-x)) + .5
			d := min(edge, float64(min(y, b.h-1-y))+.5)
			if dy > 0 && edge < r {
				d = r - math.Hypot(r-edge, dy)
			}
			col := fill
			if d < b.scale+.5 {
				col = edgeTint(rim, fill, max(0, d-b.scale+.5))
			}
			if d < .5 {
				col = edgeTint(parent, col, max(0, d+.5))
			}
			row[x] = 0xff000000 | col
		}
	}
}

// A horizontal accent fade inside the antialiased button mask.
func (b edgeBuffer) primaryWash(base, accent uint32) {
	for x := 0; x < b.w; x++ {
		t := float64(x) / float64(max(1, b.w-1))
		col := edgeTint(base, accent, .38*smoothStep(t))
		for i := x; i < len(b.pix); i += b.w {
			if b.pix[i] == (0xff000000 | base) {
				b.pix[i] = 0xff000000 | col
			}
		}
	}
}
