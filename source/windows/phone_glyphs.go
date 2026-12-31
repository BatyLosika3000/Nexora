package main

import (
	"image"
	"math"
	"strconv"
	"sync"

	_ "embed"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Rasterize TrueType outlines at the compositor's physical pixel size. Sharing
// an immutable coverage mask keeps preview and dock identical; no scaling of a
// pre-rendered bitmap, ClearType colour fringes, or per-frame font reads.
//
//go:embed fonts/dock-numerals.ttf
var phoneFontData []byte

var phoneFace = sync.OnceValue(func() *opentype.Font {
	f, err := opentype.Parse(phoneFontData)
	if err != nil {
		panic(err)
	}
	return f
})
var phoneMasks struct {
	sync.Mutex
	slots [8]struct {
		value, em64 int
		mask        *image.Alpha
	}
	next int
}

func phoneLabelMask(percent, em64 int) *image.Alpha {
	phoneMasks.Lock()
	defer phoneMasks.Unlock()
	for _, s := range phoneMasks.slots {
		if s.mask != nil && s.value == percent && s.em64 == em64 {
			return s.mask
		}
	}
	f, err := opentype.NewFace(phoneFace(), &opentype.FaceOptions{Size: float64(em64) / 64, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil
	}
	defer f.Close()
	label := strconv.Itoa(percent) + "%"
	bounds, _ := font.BoundString(f, label)
	x, y := bounds.Min.X.Floor(), bounds.Min.Y.Floor()
	mask := image.NewAlpha(image.Rect(0, 0, bounds.Max.X.Ceil()-x, bounds.Max.Y.Ceil()-y))
	d := font.Drawer{Dst: mask, Src: image.White, Face: f, Dot: fixed.P(-x, -y)}
	d.DrawString(label)
	s := &phoneMasks.slots[phoneMasks.next]
	s.mask, s.value, s.em64 = mask, percent, em64
	phoneMasks.next = (phoneMasks.next + 1) % len(phoneMasks.slots)
	return mask
}
func (b edgeBuffer) phoneNumber(x, y float64, percent int, ink uint32, alpha float64) {
	if alpha <= 0 || b.scale <= 0 {
		return
	}
	if percent < 0 {
		b.box(x, y, 11, 2, 1, ink, alpha)
		return
	}
	m := phoneLabelMask(min(percent, 100), max(64, int(math.Round(15*b.scale*64))))
	if m == nil {
		return
	}
	w, h := m.Bounds().Dx(), m.Bounds().Dy()
	left, top := int(math.Round(x*b.scale-float64(w)/2)), int(math.Round(y*b.scale-float64(h)/2))
	for dy := max(0, -top); dy < min(h, b.h-top); dy++ {
		for dx := max(0, -left); dx < min(w, b.w-left); dx++ {
			if cov := m.Pix[dy*m.Stride+dx]; cov != 0 {
				b.blend((top+dy)*b.w+left+dx, ink, alpha*float64(cov)/255)
			}
		}
	}
}

// Draw around a rounded rectangle rather than joining straight chamfers at its corners.
func (b edgeBuffer) phoneOutline(cx, cy, w, h, r, stroke float64, ink uint32, alpha float64) {
	s := b.scale
	cx *= s
	cy *= s
	w *= s / 2
	h *= s / 2
	r *= s
	half := stroke * s / 2
	for j := max(0, int(math.Floor(cy-h-half-1))); j < min(b.h, int(math.Ceil(cy+h+half+1))); j++ {
		for i := max(0, int(math.Floor(cx-w-half-1))); i < min(b.w, int(math.Ceil(cx+w+half+1))); i++ {
			dx, dy := math.Abs(float64(i)+.5-cx)-w+r, math.Abs(float64(j)+.5-cy)-h+r
			d := math.Hypot(max(0, dx), max(0, dy)) + min(0, max(dx, dy)) - r
			b.blend(j*b.w+i, ink, alpha*max(0, min(1, half+.5-math.Abs(d))))
		}
	}
}
