package main

import (
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"math"
	"unsafe"
)

type shadowWindow struct {
	h       win.HWND
	layer   edgeLayer
	key     shadowKey
	visible bool
}
type shadowKey struct {
	style        dockStyle
	contour      noticeContour
	scale, alpha float64
	width        int
	origin       win.POINT
	owner        win.HWND
}

func (w *shadowWindow) hide() {
	if w.visible {
		win.ShowWindow(w.h, win.SW_HIDE)
		w.visible = false
	}
}
func (w *shadowWindow) close() {
	if w.h != 0 {
		win.DestroyWindow(w.h)
	}
	w.layer.free()
	*w = shadowWindow{}
}
func (w *shadowWindow) show(owner win.HWND, origin win.POINT, width int, s float64, c noticeContour, alpha float64) {
	if !appearance.haloEnabled() || c.h <= 8 || alpha < .004 || owner == 0 {
		w.hide()
		return
	}
	key := shadowKey{appearance.dockStyle, c, s, alpha, width, origin, owner}
	if w.visible && key == w.key {
		return
	}
	if w.h == 0 {
		w.h = win.CreateWindowEx(win.WS_EX_TOOLWINDOW|win.WS_EX_NOACTIVATE|win.WS_EX_LAYERED|win.WS_EX_TRANSPARENT, windows.StringToUTF16Ptr("STATIC"), windows.StringToUTF16Ptr(""), win.WS_POPUP, 0, 0, 1, 1, 0, 0, win.GetModuleHandle(nil), nil)
		if w.h == 0 {
			return
		}
	}
	pad := int(math.Ceil(38 * s))
	height := float64(noticeSurfaceHeight)
	if c.h > height || w.layer.h > int(math.Ceil((height+48)*s))+pad {
		height = max(440, c.h)
	}
	pw, ph := width+2*pad, int(math.Ceil((height+48)*s))+pad
	if !w.layer.prepare(pw, ph, s) {
		w.hide()
		return
	}
	appearance.halo(w.layer.edgeBuffer, float64(pw)/2/s, float64(pad)/s, c, 1)
	dst := win.POINT{X: origin.X - int32(pad), Y: origin.Y - int32(pad)}
	src := win.POINT{}
	size := [2]int32{int32(pw), int32(ph)}
	blend := [4]byte{0, 0, byte(math.Round(255 * min(1, alpha))), 1}
	ok, _, _ := edgeUpdate.Call(uintptr(w.h), 0, uintptr(unsafe.Pointer(&dst)), uintptr(unsafe.Pointer(&size)), uintptr(w.layer.dc), uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	if ok == 0 {
		w.hide()
		return
	}
	if !win.SetWindowPos(w.h, owner, 0, 0, 0, 0, win.SWP_NOACTIVATE|win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_SHOWWINDOW) {
		w.hide()
		return
	}
	w.visible = true
	w.key = key
}
