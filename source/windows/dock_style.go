package main

import "math"

// Zero values preserve a pre-Alpha 8 configuration. All effects are local:
// the dock never reads pixels from the user's desktop.
type dockStyle struct {
	Glass       int    `json:"glass"`
	Shine       int    `json:"shine"`
	Tint        int    `json:"tint"`
	Rim         int    `json:"rim"`
	Light       int    `json:"light"`
	Shadow      int    `json:"shadow"`
	Softness    int    `json:"softness"`
	Lift        int    `json:"lift"`
	Glow        int    `json:"glow"`
	GlowColor   uint32 `json:"glowColor"`
	ShadowColor uint32 `json:"shadowColor"`
	MarkColor   uint32 `json:"markColor"`
	MarkWidth   int    `json:"markWidth"`
	MarkHeight  int    `json:"markHeight"`
	MarkCustom  bool   `json:"markCustom"`
}

func (d dockStyle) bounded() dockStyle {
	for _, v := range []*int{&d.Glass, &d.Shine, &d.Tint, &d.Rim, &d.Light, &d.Shadow, &d.Glow} {
		*v = max(0, min(100, *v))
	}
	d.Softness = max(0, min(28, d.Softness))
	d.Lift = max(-8, min(16, d.Lift))
	d.MarkWidth = max(0, min(34, d.MarkWidth))
	d.MarkHeight = max(0, min(6, d.MarkHeight))
	d.MarkColor &= 0xffffff
	d.ShadowColor &= 0xffffff
	d.GlowColor &= 0xffffff
	return d
}
func (a panelAppearance) mark(b edgeBuffer, mid, h, alpha float64) {
	col, w, t := uint32(islandGreen), 26., 3.5
	if a.MarkCustom {
		col = a.MarkColor
		w = float64(max(4, a.MarkWidth))
		t = float64(max(1, a.MarkHeight))
	}
	b.capsule(mid, min(3.5, h/2), w, min(t, h), col, alpha)
}
func (a panelAppearance) lit() bool { return a.Glass+a.Shine+a.Rim+a.Tint > 0 }
func (a panelAppearance) lightRow(bg uint32, t float64) uint32 {
	if !a.lit() {
		return bg
	}
	u := 1 - min(1, max(0, t))
	v := edgeTint(bg, a.Accent, float64(a.Tint)*.0024*(.45+.55*u))
	v = edgeTint(v, 0xffffff, float64(a.Glass)*.0015*u*u*u)
	return edgeTint(v, a.Accent, float64(a.Glass)*.0012*t*t*t*t)
}

// Paint a curved specular band, translucent bevel and a fine inner rim.
// Stay inside the silhouette. Text, icons and buttons are composited later.
func (a panelAppearance) optics(b edgeBuffer, mid float64, c noticeContour, alpha float64) {
	if !a.lit() || c.w < 1 || c.h < 8 || alpha <= 0 {
		return
	}
	s := b.scale
	half := c.w / 2
	light := float64(a.Light) / 100
	for y := 0; y < min(b.h, int(math.Ceil(c.h*s))); y++ {
		v := (float64(y) + .5) / s
		t := v / c.h
		hw := c.halfWidth(v)
		if hw <= 0 {
			continue
		}
		row := alpha * smoothStep((c.h-7)/20)
		if c.top == 0 {
			row *= smoothStep(v / 3)
		}
		wave := light - .50 + .52*t - .28*t*t + .06*smoothStep((c.w-100)/340)
		// The broad, flat centre has only a glint. Skip the remaining
		// area instead of evaluating an arc and Fresnel term for every pixel.
		start, end := max(0, int((mid-hw)*s)), min(b.w, int(math.Ceil((mid+hw)*s)))
		topBottom := min(v, c.h-v) < 7
		safe := min(hw-7, half-max(c.r, c.top))
		if topBottom || safe <= 0 {
			safe = 0
		}
		innerL := max(start, int(math.Ceil((mid-safe)*s)))
		innerR := min(end, int((mid+safe)*s))
		if innerL > innerR {
			innerL, innerR = end, end
		}
		spec := float64(a.Shine) * .0021 * row * (1 - t) * (1 - t)
		center := (mid+wave*c.w)*s - .5
		slope := 4.7 / (c.w * s)
		if spec > .00195 && innerR > innerL {
			for x := max(innerL, int(center-1/slope)); x < min(innerR, int(center+1/slope)+1); x++ {
				q := max(0, 1-math.Abs(float64(x)-center)*slope)
				b.white(y*b.w+x, spec*q*q)
			}
		}
		for x := start; x < end; x++ {
			if x == innerL {
				x = innerR
				if x >= end {
					break
				}
			}
			dx := (float64(x)+.5)/s - mid
			ad := math.Abs(dx)
			dist := min(hw-ad, c.h-v)
			if c.top > 0 {
				dist = min(dist, v)
			}
			if c.top > 0 && v < c.top && ad > half-c.top {
				u, vv := ad-half+c.top, c.top-v
				dist = c.top - math.Sqrt(u*u+vv*vv)
			}
			if c.r > 0 && v > c.h-c.r && ad > half-c.r {
				u, vv := ad-half+c.r, v-c.h+c.r
				dist = c.r - math.Sqrt(u*u+vv*vv)
			}
			if dist <= 0 {
				continue
			}
			fresnel := max(0, 1-dist/7)
			q := max(0, 1-math.Abs(float64(x)-center)*slope)
			h := spec*q*q + row*(float64(a.Rim)*.006*max(0, 1-dist/1.6)+float64(a.Glass)*.002*fresnel*fresnel*(.45+1.1*ad/c.w))
			b.white(y*b.w+x, h*min(1, dist*s*2))
		}
	}
}

// Premultiplied white over RGBA, two channels per multiply.
func (b edgeBuffer) white(i int, opacity float64) {
	if opacity < .00195 {
		return
	}
	a := uint32(min(1, opacity)*255 + .5)
	inv := 255 - a
	d := b.pix[i]
	pair := func(x uint32) uint32 {
		v := (x&0xff00ff)*inv + 0x800080
		return ((v + ((v >> 8) & 0xff00ff)) >> 8) & 0xff00ff
	}
	b.pix[i] = a*0x01010101 + pair(d) + (pair(d>>8) << 8)
}
func (a panelAppearance) haloEnabled() bool { return a.Shadow > 0 || a.Glow > 0 }

// Soft signed-distance falloff. The shadow has its own click-through surface,
// so transparent margins cannot intercept clicks or file drops.
func (a panelAppearance) halo(b edgeBuffer, mid, top float64, c noticeContour, alpha float64) {
	if !a.haloEnabled() || c.h < 8 || c.w <= 0 || alpha <= 0 {
		return
	}
	alpha *= smoothStep((c.h - 7) / 21)
	s := b.scale
	spread := float64(max(2, a.Softness))
	lift := float64(a.Lift)
	end := min(b.h, int(math.Ceil((c.h+top+spread+max(0, lift))*s)))
	for y := 0; y < end; y++ {
		v := (float64(y)+.5)/s - top
		inside := c.halfWidth(v)
		if v == c.h {
			inside = c.halfWidth(c.h - 1e-6)
		}
		half := c.w / 2
		// The flat shadow below the panel is constant along each row.
		// Generate only one side when the layer is centred.
		center := mid * s
		mirror := math.Abs(center-float64(b.w)/2) < 1e-6
		hi := min(b.w, int(math.Ceil((mid+half+spread)*s)))
		lo := max(0, int((mid-half-spread)*s))
		if mirror {
			lo = b.w / 2
		}
		if mirror && inside > 0 {
			lo = max(lo, int(math.Floor((mid+inside)*s+.5)))
		}
		type arc struct {
			edge, vertical, radius float64
			skip                   bool
		}
		cut := func(py float64) arc {
			if py < 0 && c.top == 0 {
				return arc{skip: true}
			}
			r := c.top
			if py > c.h/2 {
				r = c.r
			}
			dy := max(0, r-py, py-c.h+r)
			return arc{half - r, dy * dy, r, false}
		}
		shadow, glow := cut(v-lift), cut(v)
		fall := func(k arc, dx float64) float64 {
			if k.skip {
				return 0
			}
			off := max(0, dx-k.edge)
			return smoothStep(1 - max(0, math.Sqrt(off*off+k.vertical)-k.radius)/spread)
		}
		flat := min(shadow.edge, glow.edge)
		var fixed uint32
		ready := false
		for x := lo; x < hi; x++ {
			dx := math.Abs((float64(x)+.5)/s - mid)
			if inside > 0 && dx <= inside {
				continue
			}
			i := y*b.w + x
			if dx <= flat && ready {
				b.pix[i] = fixed
			} else {
				if a.Shadow > 0 {
					b.blend(i, a.ShadowColor, alpha*.008*float64(a.Shadow)*fall(shadow, dx))
				}
				if a.Glow > 0 {
					b.blend(i, a.GlowColor, alpha*.006*float64(a.Glow)*fall(glow, dx))
				}
				if dx <= flat {
					fixed = b.pix[i]
					ready = true
				}
			}
			if mirror {
				b.pix[y*b.w+b.w-1-x] = b.pix[i]
			}
		}
	}
}
