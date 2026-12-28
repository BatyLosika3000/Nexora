package main

import "math"

// Premultiplied BGRA, one native pixel per sample.
type edgeBuffer struct {
	pix   []uint32
	w, h  int
	scale float64
}

func (b edgeBuffer) blend(i int, color uint32, opacity float64) {
	if opacity <= 0 {
		return
	}
	if opacity >= 1 {
		b.pix[i] = 0xff000000 | color
		return
	}
	a := uint32(opacity*255 + .5)
	inv := 255 - a
	dst := b.pix[i]
	v := (a + ((dst>>24)*inv+127)/255) << 24
	for k := uint(0); k < 24; k += 8 {
		v |= (((color>>k&255)*a + (dst>>k&255)*inv + 127) / 255) << k
	}
	b.pix[i] = v
}
func (b edgeBuffer) box(cx, cy, w, h, r float64, color uint32, opacity float64) {
	s := b.scale
	cx *= s
	cy *= s
	w *= s * .5
	h *= s * .5
	r = min(r*s, w, h)
	for y := max(0, int(cy-h-1)); y < min(b.h, int(cy+h+1)); y++ {
		dy := math.Abs(float64(y)+.5-cy) - h + r
		for x := max(0, int(cx-w-1)); x < min(b.w, int(cx+w+1)); x++ {
			dx := math.Abs(float64(x)+.5-cx) - w + r
			d := max(dx, dy)
			if dx > 0 && dy > 0 {
				d = math.Sqrt(dx*dx + dy*dy)
			}
			b.blend(y*b.w+x, color, opacity*min(1, r+.5-d))
		}
	}
}
func (b edgeBuffer) sheet(x, y, size float64, link bool, accent uint32, alpha float64) {
	if link {
		for _, k := range []float64{-.15, .15} {
			b.box(x+k*size, y+k*size, .66*size, .47*size, size*.22, accent, alpha)
			b.box(x+k*size, y+k*size, .51*size, .32*size, size*.16, 0xffffff, alpha)
		}
		return
	}
	b.box(x, y+size*.03, size*.79, size*1.04, size*.14, 0x0b253f, .30*alpha)
	b.box(x, y, size*.75, size, size*.12, 0xf6fbff, alpha)
	for i, w := range []float64{.39, .39, .25} {
		b.box(x+size*(w-.39)/2, y+size*(float64(i)*.16-.16), size*w, size*.056, size*.028, accent, alpha)
	}
}

func edgeNear(dx, dy int32, dpi int) bool {
	s := float64(max(1, dpi)) / 96
	return dy >= 0 && float64(dy) < 56*s && math.Abs(float64(dx)) <= 130*s
}
func edgeTint(a, b uint32, t float64) uint32 {
	var c uint32
	for k := uint(0); k < 24; k += 8 {
		c |= uint32(math.Round(float64(a>>k&255)*(1-t)+float64(b>>k&255)*t)) << k
	}
	return c
}

// A rounded, translucent handle. Leave the top row reachable at the screen edge.
func (b edgeBuffer) handle(mid, enter, hover, fade float64, light bool) {
	b.strip(mid, enter, hover, fade, light, 1, 0, 0)
}
func (b edgeBuffer) strip(mid, enter, hover, fade float64, light bool, progress, phase float64, status uint32) {
	if fade <= 0 {
		return
	}
	w := (110 + 34*enter + 28*hover) * fade
	h := (7 + 3*hover) * fade
	cy := 4.5 + 1.5*hover
	left, right := uint32(0xcbb7ff), uint32(0x74deff)
	if light {
		left, right = 0x7754d9, 0x148bce
	}
	if status != 0 {
		left, right = status, edgeTint(status, 0xffffff, .22)
	}
	center := .5 - .5*math.Cos(phase)
	for j := 5; j > 0; j-- {
		p := float64(j)
		b.box(mid, cy+1, w+p*2, h+p*2, h/2+p, 0x393363, fade*(.016+.009*hover))
	}
	s := b.scale
	half := max(0, (w-h)*s*.5)
	for y := 0; y < min(b.h, int((cy+h/2)*s+1)); y++ {
		dy := float64(y) + .5 - cy*s
		for x := max(0, int((mid-w/2)*s-1)); x < min(b.w, int((mid+w/2)*s+1)); x++ {
			dx := float64(x) + .5 - mid*s
			d := math.Hypot(max(0, math.Abs(dx)-half), dy) - h*s*.5
			if d >= .5 {
				continue
			}
			t := min(1., max(0., dx/(w*s)+.5))
			color := edgeTint(left, right, t*t*(3-2*t))
			active := min(1., max(0., (progress-t)*w*s+.5))
			if progress < 0 {
				u := max(0., 1-math.Abs(t-center)/.24)
				active = u * u * (3 - 2*u)
			}
			color = edgeTint(edgeTint(color, 0x64647e, .68), color, active)
			shine := math.Max(0, 1-math.Abs(dy/(h*s)+.32)*5)
			b.blend(y*b.w+x, edgeTint(color, 0xffffff, .34*shine), fade*(.55+.45*active)*min(1, .5-d))
		}
	}
}

// Rasterize a round-ended path directly in native pixels; no bitmap scaling.
type edgePoint struct{ x, y float64 }

func (b edgeBuffer) strokePath(points []edgePoint, width float64, color uint32, opacity float64) {
	if len(points) < 2 || opacity <= 0 {
		return
	}
	s := b.scale
	loX, hiX, loY, hiY := points[0].x, points[0].x, points[0].y, points[0].y
	for _, p := range points {
		loX = min(loX, p.x)
		hiX = max(hiX, p.x)
		loY = min(loY, p.y)
		hiY = max(hiY, p.y)
	}
	h := width * s / 2
	for y := max(0, int(math.Floor(loY*s-h-1))); y < min(b.h, int(math.Ceil(hiY*s+h+1))); y++ {
		for x := max(0, int(math.Floor(loX*s-h-1))); x < min(b.w, int(math.Ceil(hiX*s+h+1))); x++ {
			d := math.Inf(1)
			for i := 1; i < len(points); i++ {
				a, c := points[i-1], points[i]
				dx, dy := (c.x-a.x)*s, (c.y-a.y)*s
				px, py := float64(x)+.5-a.x*s, float64(y)+.5-a.y*s
				t := 0.
				if den := dx*dx + dy*dy; den > 0 {
					t = max(0, min(1, (px*dx+py*dy)/den))
				}
				d = min(d, math.Hypot(px-t*dx, py-t*dy))
			}
			b.blend(y*b.w+x, color, opacity*max(0, min(1, h+.5-d)))
		}
	}
}
func (b edgeBuffer) transportBadge(x, y float64, channel transferTransport, light bool, alpha float64) {
	if channel == transportUnknown || alpha <= 0 {
		return
	}
	bg, fg := uint32(0x282737), uint32(0xdbd5ff)
	if light {
		bg, fg = 0xf2efff, 0x5143a3
	}
	b.box(x, y, 21, 21, 10.5, bg, alpha*.96)
	if channel == transportBluetooth {
		b.strokePath([]edgePoint{{x - 4, y - 4}, {x + 4, y + 4}, {x, y + 8}, {x, y - 8}, {x + 4, y - 4}, {x - 4, y + 4}}, 1.45, fg, alpha)
	} else if channel == transportWiFi {
		for _, r := range []float64{9, 5.5} {
			var arc [9]edgePoint
			for i := range arc {
				a := (-math.Pi * .76) + float64(i)/8*math.Pi*.52
				arc[i] = edgePoint{x + r*math.Cos(a), y + 5 + r*math.Sin(a)}
			}
			b.strokePath(arc[:], 1.45, fg, alpha)
		}
		b.box(x, y+5, 2.7, 2.7, 1.35, fg, alpha)
	}
}

// A true capsule: no polygonal/GDI corners even at a fractional DPI.
func (b edgeBuffer) capsule(cx, cy, w, h float64, col uint32, alpha float64) {
	s := b.scale
	cx *= s
	cy *= s
	w *= s
	h *= s
	if w <= 0 || h <= 0 {
		return
	}
	r := min(w, h) / 2
	straight := max(0, w/2-r)
	for y := max(0, int(math.Floor(cy-r))); y < min(b.h, int(math.Ceil(cy+r))); y++ {
		for x := max(0, int(math.Floor(cx-w/2))); x < min(b.w, int(math.Ceil(cx+w/2))); x++ {
			coverage := 0.
			for k := 0; k < 16; k++ {
				dy := float64(y) + (float64(k)+.5)/16 - cy
				if math.Abs(dy) >= r {
					continue
				}
				hw := straight + math.Sqrt(max(0, r*r-dy*dy))
				coverage += max(0, min(float64(x+1), cx+hw)-max(float64(x), cx-hw))
			}
			b.blend(y*b.w+x, col, alpha*coverage/16)
		}
	}
}
