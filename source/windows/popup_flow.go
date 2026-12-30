package main

import "math"

const popupFlowOpen = islandCenter
const popupFlowClose = islandClose

func smootherStep(t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= 1-1e-12 {
		return 1
	}
	return t * t * t * (t*(t*6-15) + 10)
}

// Width and height grow at different rates. The top stays fixed while
// concave shoulders widen and lower corners unfurl. Reverse exactly the
// same geometry on close; the actual text remains native and unscaled.
func popupFlow(t, sourceW, sourceH, targetW, targetH float64) (noticeContour, float64) {
	t = max(0, min(1, t))
	w := sourceW + (targetW-sourceW)*smootherStep(t/.88)
	h := sourceH + (targetH-sourceH)*smootherStep((t-.045)/.955)
	c := newNoticeContour(w, h)
	c.r = min(w/2, h*.57, c.r)
	c.flare = min(c.flare, h*.51, max(0, h-c.r))
	return c, smootherStep((t - .34) / .66)
}

// Whole pixel rectangles lying safely inside the alpha silhouette. The
// native edit surface covers only these pixels; the separate antialiased
// backing supplies the curved edge and is click-through.
type popupBand struct{ left, top, right, bottom int32 }

func popupInterior(c noticeContour, width, height int32, scale float64) []popupBand {
	var bands []popupBand
	mid := float64(width) / 2
	// Keep the full highlight inside the antialiased layer, even at high DPI.
	inset := 1.5 * scale
	for y := int32(math.Ceil(7 * scale)); y < min(height, int32(math.Floor(c.h*scale-inset))); y++ {
		hw := min(c.halfWidth(max(0, float64(y)-inset)/scale), c.halfWidth(min(c.h-1e-8, (float64(y+1)+inset)/scale))) * scale
		left := max(0, int32(math.Ceil(mid-hw+inset)))
		right := min(width, int32(math.Floor(mid+hw-inset)))
		if right <= left {
			continue
		}
		if n := len(bands); n > 0 && bands[n-1].left == left && bands[n-1].right == right && bands[n-1].bottom == y {
			bands[n-1].bottom = y + 1
		} else {
			bands = append(bands, popupBand{left, y, right, y + 1})
		}
	}
	return bands
}

// Maintain one material opacity even though the editable popup uses two
// native windows. The foreground's contribution is accounted for below it.
func popupBackingFraction(opacity, foreground float64) float64 {
	opacity = max(0, min(1, opacity))
	foreground = max(0, min(1, foreground))
	if foreground >= 1 {
		return 0
	}
	return max(0, min(1, (1-foreground)/max(1e-9, 1-opacity*foreground)))
}
