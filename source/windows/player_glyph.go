package main

import "math"

// Analytic strokes and subpixel triangle coverage, independent of symbol fonts.
func playerGlyph(b edgeBuffer, a string, x, y float64, col uint32, op float64) {
	line := func(x1, y1, x2, y2 float64) {
		b.strokePath([]edgePoint{{x + x1, y + y1}, {x + x2, y + y2}}, 1.8, col, op)
	}
	switch a {
	case "send":
		line(0, 7, 0, -7)
		line(-6, -1, 0, -7)
		line(0, -7, 6, -1)
	case "reply":
		line(-7, -2, -2, -7)
		line(-7, -2, -2, 3)
		b.strokePath([]edgePoint{{x - 7, y - 2}, {x + 1, y - 2}, {x + 4, y - 1.6}, {x + 6, y}, {x + 7, y + 2.5}, {x + 7, y + 6}}, 1.8, col, op)
	case "history":
		for _, v := range []float64{-5, 0, 5} {
			line(-7, v, 7, v)
		}
	case "pause":
		for _, v := range []float64{-3.6, 3.6} {
			b.box(x+v, y, 4.2, 16, 1.9, col, op)
		}
	case "play", "prev", "next":
		dir := 1.
		if a == "prev" {
			dir = -1
		}
		if a != "play" {
			line(dir*7, -7, dir*7, 7)
			x -= dir * 2
		}
		s := b.scale
		for j := max(0, int((y-9)*s)); j < min(b.h, int((y+9)*s+1)); j++ {
			for i := max(0, int((x-9)*s)); i < min(b.w, int((x+10)*s+1)); i++ {
				n := 0
				for v := 0; v < 4; v++ {
					for u := 0; u < 4; u++ {
						dx := dir * ((float64(i)+(float64(u)+.5)/4)/s - x)
						dy := math.Abs((float64(j)+(float64(v)+.5)/4)/s - y)
						if dx >= -5 && dx <= 8 && dy <= (8-dx)*.62 {
							n++
						}
					}
				}
				b.blend(j*b.w+i, col, op*float64(n)/16)
			}
		}
	case "sound":
		b.strokePath([]edgePoint{{x - 9, y - 3}, {x - 5, y - 3}, {x, y - 7}, {x, y + 7}, {x - 5, y + 3}, {x - 9, y + 3}, {x - 9, y - 3}}, 1.65, col, op)
		for _, r := range []float64{5, 9} {
			var arc [13]edgePoint
			for i := range arc {
				t := float64(i-6) * .14
				arc[i] = edgePoint{x + 1 + r*math.Cos(t), y + r*math.Sin(t)}
			}
			b.strokePath(arc[:], 1.6, col, op)
		}
	case "clear":
		line(-7, -5, 7, -5)
		line(-3, -8, 3, -8)
		line(-5, -4, -4, 7)
		line(5, -4, 4, 7)
		line(-4, 7, 4, 7)
		line(-2, -2, -2, 4)
		line(2, -2, 2, 4)
	case "close":
		line(-5, -5, 5, 5)
		line(-5, 5, 5, -5)
	case "media":
		line(4, -7, 4, 3)
		line(4, -7, -3, -5)
		line(-3, -5, -3, 5)
		b.box(x-5, y+5, 6, 5, 2.5, col, op)
		b.box(x+2, y+3, 6, 5, 2.5, col, op)
	}
}

// Two quadrilaterals converge into the two halves of one triangle; the
// union is sampled together so there is no seam or doubled-alpha overlap.
func toggleMorphGlyph(b edgeBuffer, x, y, pause float64, col uint32, op float64) {
	pause = max(0, min(1, pause))
	tri := [2][4]edgePoint{
		{{-5, -8}, {-5, -8}, {1, -4.3}, {1, 4.3}},
		{{-5, -8}, {8, 0}, {-5, 8}, {-5, 8}},
	}
	// Split triangle vertically into two non-overlapping polygons.
	tri[0] = [4]edgePoint{{-5, -8}, {1, -4.3}, {1, 4.3}, {-5, 8}}
	tri[1] = [4]edgePoint{{1, -4.3}, {8, 0}, {8, 0}, {1, 4.3}}
	bars := [2][4]edgePoint{
		{{-5.7, -8}, {-1.5, -8}, {-1.5, 8}, {-5.7, 8}},
		{{1.5, -8}, {5.7, -8}, {5.7, 8}, {1.5, 8}},
	}
	var polys [2][4]edgePoint
	for k := range polys {
		for i := range polys[k] {
			polys[k][i] = edgePoint{morphMix(tri[k][i].x, bars[k][i].x, pause), morphMix(tri[k][i].y, bars[k][i].y, pause)}
		}
	}
	inside := func(p [4]edgePoint, x, y float64) bool {
		for i, a := range p {
			v := p[(i+1)%4]
			if (v.x-a.x)*(y-a.y)-(v.y-a.y)*(x-a.x) < -1e-8 {
				return false
			}
		}
		return true
	}
	s := b.scale
	for j := max(0, int((y-10)*s)); j < min(b.h, int((y+10)*s+1)); j++ {
		for i := max(0, int((x-10)*s)); i < min(b.w, int((x+10)*s+1)); i++ {
			n := 0
			for v := 0; v < 4; v++ {
				for u := 0; u < 4; u++ {
					dx := (float64(i)+(float64(u)+.5)/4)/s - x
					dy := (float64(j)+(float64(v)+.5)/4)/s - y
					if inside(polys[0], dx, dy) || inside(polys[1], dx, dy) {
						n++
					}
				}
			}
			b.blend(j*b.w+i, col, op*float64(n)/16)
		}
	}
}
