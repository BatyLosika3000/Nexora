package main

import (
	"fmt"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"math"
	"time"
	"unsafe"
)

var edgeUpdate = dropUser.NewProc("UpdateLayeredWindow")
var edgeFlush = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmFlush")

type edgeLayer struct {
	edgeBuffer
	dc     win.HDC
	bitmap win.HBITMAP
	old    win.HGDIOBJ
}

func (l *edgeLayer) free() {
	if l.dc != 0 {
		win.SelectObject(l.dc, l.old)
		win.DeleteObject(win.HGDIOBJ(l.bitmap))
		win.DeleteDC(l.dc)
	}
	*l = edgeLayer{}
}
func (l *edgeLayer) prepare(w, h int, s float64) bool {
	if w < 1 || h < 1 {
		return false
	}
	if l.w == w && l.h == h && l.scale == s {
		clear(l.pix)
		return true
	}
	l.free()
	l.dc = win.CreateCompatibleDC(0)
	if l.dc == 0 {
		return false
	}
	info := win.BITMAPINFOHEADER{BiSize: 40, BiWidth: int32(w), BiHeight: -int32(h), BiPlanes: 1, BiBitCount: 32}
	var ptr unsafe.Pointer
	l.bitmap = win.CreateDIBSection(l.dc, &info, 0, &ptr, 0, 0)
	if l.bitmap == 0 || ptr == nil {
		l.free()
		return false
	}
	l.old = win.SelectObject(l.dc, win.HGDIOBJ(l.bitmap))
	l.edgeBuffer = edgeBuffer{unsafe.Slice((*uint32)(ptr), w*h), w, h, s}
	clear(l.pix)
	return true
}
func (z *dropZone) render(now time.Time, scale, a float64) {
	l := &z.layer
	w, h := int(math.Ceil(noticeSurfaceWidth*scale)), int(math.Ceil(noticeSurfaceHeight*scale))
	if !l.prepare(w, h, scale) {
		return
	}
	p := &z.painter
	// This is a paint-only instance; z owns the actual layered HWND/DIB.
	p.layer = *l
	if !p.mask.prepare(w, h, scale) {
		return
	}
	p.fonts(int(math.Round(scale * 96)))
	p.bg, p.ink, p.secondary, p.highlight = appearance.Background, appearance.Text, appearance.muted(), appearance.Accent
	p.zone = z
	p.started = z.transferStart
	p.fill = z.fill
	p.cancelUpload = z.cancel
	p.privacy = false
	x := panelMid(z.work, z.win.DPI()) - int32(w)/2
	y := z.work.Top
	mid := float64(w) / 2 / scale
	f, moving := z.motion.sample(now)
	_ = moving
	c := appearance.flowContour(f.W, f.H, f.Card)
	appearance.paintSurface(l.edgeBuffer, mid, c, appearance.Background, 1-f.Badge, true)
	flying := !z.flight.IsZero()
	inResult := !z.resultAt.IsZero() && !now.Before(z.resultAt)
	if !z.ending.IsZero() {
		q := 1.0
		if !z.reduce {
			q = islandEase(float64(now.Sub(z.ending)) / float64(panelDuration(islandClose)))
		}
		// The connection mark is the only idle content.
		if inResult && c.h > 12 {
			tint := uint32(islandGreen)
			if z.state == "error" {
				tint = islandRed
			} else if z.state == "cancel" {
				tint = appearance.muted()
			}
			outcomeGlyph(l.edgeBuffer, mid, c.h/2, 1, tint, 1-q, z.state == "error", z.state == "cancel")
		} else if z.state == "ready" {
			drawTransferArrows(l.edgeBuffer, mid, 1-q)
		}
	} else if inResult {
		q := 1.
		if !z.reduce {
			q = islandEase(float64(now.Sub(z.resultAt)) / float64(panelDuration(islandResult)))
		}
		tint := uint32(islandGreen)
		if z.state == "error" {
			tint = islandRed
		} else if z.state == "cancel" {
			tint = appearance.muted()
		}
		if c.h > 12 {
			transferGlyphAccent(l.edgeBuffer, mid-2.5, 49, 275, mid, c.h/2, q, appearance.Accent, tint, 1, z.state == "error", z.state == "cancel")
		}
	} else if z.state == "ready" {
		drawTransferArrows(l.edgeBuffer, mid, smoothStep(f.H/38))
	} else {
		pct := z.percent
		body := z.detail
		if pct >= 0 {
			body = fmt.Sprintf("%d%% · %s", pct, z.detail)
		}
		ev := &edgeEvent{Note: Note{App: "Nexora", Title: z.caption, Body: body}, status: true, progress: true}
		p.paintCard(ev, mid, f.W, f.H, smoothStep(f.H/66), now)
	}
	panelConnectionMark(l.edgeBuffer, mid, c.h, now, z.reduce, 1)
	if flying {
		t := min(1., float64(now.Sub(z.flight))/float64(zoneFlightDuration))
		lift, size, _ := edgeFlight(t)
		origin := float64(z.flightX-x) / scale
		cx := origin + (mid-origin)*lift/1.22
		l.sheet(cx, 39-46*lift, 44*size, z.flightLink, appearance.Accent, 1-zoneEase((t-.70)/.30))
	} else {
		clear(p.mask.pix)
		p.mask.attached(mid, c, 0xffffff, 1)
		for i, pix := range l.pix {
			capA := p.mask.pix[i] >> 24
			oldA := pix >> 24
			if oldA > capA && oldA > 0 {
				v := capA << 24
				for k := uint(0); k < 24; k += 8 {
					v |= ((pix >> k & 255) * capA / oldA) << k
				}
				l.pix[i] = v
			}
		}
	}
	dst := win.POINT{X: x, Y: y}
	size := [2]int32{int32(w), int32(h)}
	src := win.POINT{}
	blend := [4]byte{0, 0, byte(math.Round(float64(appearance.Opacity) * 2.55)), 1}
	ok, _, _ := edgeUpdate.Call(uintptr(z.win.Handle()), 0, uintptr(unsafe.Pointer(&dst)), uintptr(unsafe.Pointer(&size)), uintptr(l.dc), uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	if ok != 0 && z.width == 0 {
		win.ShowWindow(z.win.Handle(), win.SW_SHOWNOACTIVATE)
	}
	if ok != 0 {
		z.contour = c
		z.width = int32(w)
		z.paintWidth = int(math.Round(float64(w) / scale))
		z.paintDPI = int(math.Round(scale * 96))
	}
}

func drawTransferArrows(b edgeBuffer, mid, alpha float64) {
	for i, dx := range []float64{-35, 0, 35} {
		x := mid + dx
		op := alpha * (.55 + .45*float64(1-int(math.Abs(float64(i-1)))))
		b.strokePath([]edgePoint{{x - 8, 26}, {x, 18}, {x + 8, 26}}, 2.8, appearance.Accent, op)
		b.strokePath([]edgePoint{{x - 8, 34}, {x, 26}, {x + 8, 34}}, 2.2, appearance.Accent, op*.7)
	}
}
