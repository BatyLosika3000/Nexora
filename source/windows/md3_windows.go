package main

import (
	"math"
	"syscall"
	"unsafe"

	"github.com/lxn/walk"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

func mdColor(rgb uint32) walk.Color { return walk.RGB(byte(rgb>>16), byte(rgb>>8), byte(rgb)) }
func mdRGB(c walk.Color) uint32     { return uint32(c.R())<<16 | uint32(c.G())<<8 | uint32(c.B()) }
func mdParentColor(w walk.Widget) uint32 {
	for p := w.Parent(); p != nil; {
		if b, ok := p.Background().(*walk.SolidColorBrush); ok {
			return mdRGB(b.Color())
		}
		up, ok := p.(walk.Widget)
		if !ok {
			break
		}
		p = up.Parent()
	}
	return mdBase
}

type mdSkin struct {
	w                 walk.Widget
	kind, role        string
	hover             bool
	layer             edgeLayer
	rectW, rectH, dpi int
	listBrush         win.HBRUSH
}

var mdSkins = map[win.HWND]*mdSkin{}
var mdComctl = windows.NewLazySystemDLL("comctl32.dll")
var mdSetSubclass = mdComctl.NewProc("SetWindowSubclass")
var mdDefSubclass = mdComctl.NewProc("DefSubclassProc")
var mdRemoveSubclass = mdComctl.NewProc("RemoveWindowSubclass")
var mdSubclass uintptr

func init() { mdSubclass = syscall.NewCallback(mdWindowProc) }

var mdTrack = dropUser.NewProc("TrackMouseEvent")
var mdGdi = windows.NewLazySystemDLL("gdi32.dll")
var mdTitleDwm = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")

func mdNativeDefault(hwnd win.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	v, _, _ := mdDefSubclass.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return v
}
func mdAttach(w walk.Widget, kind, role string) {
	h := w.Handle()
	if _, ok := mdSkins[h]; ok {
		return
	}
	if ok, _, _ := mdSetSubclass.Call(uintptr(h), mdSubclass, 1, 0); ok == 0 {
		return
	}
	mdSkins[h] = &mdSkin{w: w, kind: kind, role: role}
	w.GraphicsEffects().Clear()
	win.InvalidateRect(h, nil, false)
}
func mdWindowProc(hwnd win.HWND, msg uint32, wParam, lParam, id, ref uintptr) uintptr {
	s := mdSkins[hwnd]
	if s == nil {
		return mdNativeDefault(hwnd, msg, wParam, lParam)
	}
	switch msg {
	case win.WM_WINDOWPOSCHANGING:
		if s.kind == "surface" && lParam != 0 {
			(*win.WINDOWPOS)(unsafe.Pointer(lParam)).Flags |= win.SWP_NOCOPYBITS
		}
	case win.WM_NCDESTROY:
		s.layer.free()
		if s.listBrush != 0 {
			win.DeleteObject(win.HGDIOBJ(s.listBrush))
		}
		delete(mdSkins, hwnd)
		mdRemoveSubclass.Call(uintptr(hwnd), mdSubclass, 1)
		return mdNativeDefault(hwnd, msg, wParam, lParam)
	case win.WM_MOUSEMOVE:
		if !s.hover {
			s.hover = true
			var track = struct {
				Size, Flags uint32
				HWND        win.HWND
				HoverTime   uint32
			}{Flags: 2, HWND: hwnd}
			track.Size = uint32(unsafe.Sizeof(track))
			mdTrack.Call(uintptr(unsafe.Pointer(&track)))
			win.InvalidateRect(hwnd, nil, false)
		}
	case win.WM_MOUSELEAVE:
		s.hover = false
		win.InvalidateRect(hwnd, nil, false)
	case win.WM_CTLCOLORLISTBOX:
		if s.kind == "combo" {
			if s.listBrush == 0 {
				b, _, _ := mdGdi.NewProc("CreateSolidBrush").Call(uintptr(mdColor(mdField)))
				s.listBrush = win.HBRUSH(b)
			}
			if s.listBrush != 0 {
				win.SetTextColor(win.HDC(wParam), win.COLORREF(mdColor(mdText)))
				win.SetBkColor(win.HDC(wParam), win.COLORREF(mdColor(mdField)))
				return uintptr(s.listBrush)
			}
		}
	case win.WM_PAINT:
		if s.kind == "button" || s.kind == "check" || s.kind == "combo" {
			var ps win.PAINTSTRUCT
			dc := win.BeginPaint(hwnd, &ps)
			if dc != 0 {
				s.paint(dc)
			}
			win.EndPaint(hwnd, &ps)
			return 0
		}
	case win.WM_PRINTCLIENT:
		if s.kind == "button" || s.kind == "check" || s.kind == "combo" {
			s.paint(win.HDC(wParam))
			return 0
		}
	case win.WM_ERASEBKGND:
		if s.kind == "button" || s.kind == "check" || s.kind == "combo" {
			return 1
		}
	}
	out := mdNativeDefault(hwnd, msg, wParam, lParam)
	switch msg {
	case win.WM_SIZE, win.WM_DPICHANGED:
		if s.kind == "surface" {
			s.roundSurface()
		}
		if s.kind == "field" {
			s.fieldMargins()
		}
		win.InvalidateRect(hwnd, nil, false)
	case win.WM_ENABLE, win.WM_SETFOCUS, win.WM_KILLFOCUS, win.WM_LBUTTONDOWN, win.WM_LBUTTONUP, win.WM_KEYDOWN, win.WM_KEYUP, win.WM_SETTEXT, win.BM_SETSTATE, win.BM_SETCHECK, win.CB_SETCURSEL, win.CB_RESETCONTENT:
		win.InvalidateRect(hwnd, nil, false)
	}
	return out
}
func (s *mdSkin) roundSurface() {
	h := s.w.Handle()
	var r win.RECT
	if !win.GetClientRect(h, &r) || r.Right <= 0 || r.Bottom <= 0 {
		return
	}
	dpi := max(96, s.w.DPI())
	w, ht := int(r.Right), int(r.Bottom)
	if w == s.rectW && ht == s.rectH && dpi == s.dpi {
		return
	}
	s.rectW, s.rectH, s.dpi = w, ht, dpi
	radius := 24
	if s.role == "card" {
		radius = 18
	}
	if s.role == "status" {
		radius = 20
	}
	if s.role == "field" {
		radius = 12
	}
	diameter := uintptr(min(w, ht, radius*2*dpi/96))
	region, _, _ := mdGdi.NewProc("CreateRoundRectRgn").Call(0, 0, uintptr(w+1), uintptr(ht+1), diameter, diameter)
	if region != 0 {
		if ok, _, _ := dropUser.NewProc("SetWindowRgn").Call(uintptr(h), region, 1); ok == 0 {
			win.DeleteObject(win.HGDIOBJ(region))
		}
	}
}
func (s *mdSkin) fieldMargins() {
	h := s.w.Handle()
	dpi := max(96, s.w.DPI())
	px := int32(12 * dpi / 96)
	if _, ok := s.w.(*walk.TextEdit); ok {
		var r win.RECT
		if win.GetClientRect(h, &r) {
			r.Left += px
			r.Top += px
			r.Right = max(r.Left+1, r.Right-px)
			r.Bottom = max(r.Top+1, r.Bottom-px)
			win.SendMessage(h, win.EM_SETRECTNP, 0, uintptr(unsafe.Pointer(&r)))
		}
	} else {
		win.SendMessage(h, win.EM_SETMARGINS, 3, uintptr(uint32(px)|uint32(px)<<16))
	}
}
func (s *mdSkin) paint(dc win.HDC) {
	h := s.w.Handle()
	var r win.RECT
	if dc == 0 || !win.GetClientRect(h, &r) {
		return
	}
	w, ht := int(r.Right), int(r.Bottom)
	scale := float64(max(96, s.w.DPI())) / 96
	if !s.layer.prepare(w, ht, scale) {
		return
	}
	b := &s.layer
	parent := mdParentColor(s.w)
	for i := range b.pix {
		b.pix[i] = 0xff000000 | parent
	}
	W, H := float64(w)/scale, float64(ht)/scale
	enabled := win.IsWindowEnabled(h)
	focus := win.GetFocus() == h
	pressed := win.SendMessage(h, win.BM_GETSTATE, 0, 0)&win.BST_PUSHED != 0
	if s.kind == "combo" {
		pressed = win.SendMessage(h, win.CB_GETDROPPEDSTATE, 0, 0) != 0
	}
	text := ""
	x, right := 12., W-12
	center := false
	fg := uint32(mdText)
	switch v := s.w.(type) {
	case *walk.PushButton:
		text = v.Text()
		x, right = 8, W-8
		center = true
		bg, col, outline := mdButtonColors(s.role, parent, enabled, s.hover, pressed)
		fg = col
		if focus && enabled {
			outline = mdPrimary
		}
		if outline != 0 {
			b.box(W/2, H/2, W-2, H-2, H/2-1, outline, 1)
			b.box(W/2, H/2, W-4.5, H-4.5, H/2-2.25, bg, 1)
		} else {
			b.box(W/2, H/2, W-2, H-2, H/2-1, bg, 1)
		}
	case *walk.CheckBox:
		text = v.Text()
		x = 39
		if !enabled {
			fg = mdDisabled
		}
		if s.hover || focus {
			b.box(W/2, H/2, W-2, H-2, 12, edgeTint(parent, mdText, .06), 1)
		}
		// Native checkbox state, visually represented as an MD3 check.
		col := uint32(mdOutline)
		if focus {
			col = mdPrimary
		}
		if v.Checked() {
			b.box(17, H/2, 20, 20, 5, mdPrimary, 1)
			b.strokePath([]edgePoint{{12, H / 2}, {16, H/2 + 4}, {23, H/2 - 4}}, 2.0, mdOnPrimary, 1)
		} else {
			b.box(17, H/2, 20, 20, 5, col, 1)
			b.box(17, H/2, 17, 17, 3.8, parent, 1)
		}
	case *walk.ComboBox:
		text = v.Text()
		if text == "" {
			text = localText("Выбери уведомление")
			fg = mdMuted
		}
		col := uint32(mdOutline)
		if focus || pressed {
			col = mdPrimary
		}
		bg := uint32(mdField)
		if s.hover {
			bg = edgeTint(bg, mdText, .06)
		}
		b.box(W/2, H/2, W-1, H-1, 10, col, 1)
		b.box(W/2, H/2, W-3, H-3, 9, bg, 1)
		b.strokePath([]edgePoint{{W - 25, H/2 - 2}, {W - 20, H/2 + 3}, {W - 15, H/2 - 2}}, 1.7, mdMuted, 1)
		right = W - 35
	}
	win.BitBlt(dc, 0, 0, int32(w), int32(ht), b.dc, 0, 0, win.SRCCOPY)
	f := win.SendMessage(h, win.WM_GETFONT, 0, 0)
	var old win.HGDIOBJ
	if f != 0 {
		old = win.SelectObject(dc, win.HGDIOBJ(f))
		defer win.SelectObject(dc, old)
	}
	win.SetBkMode(dc, win.TRANSPARENT)
	win.SetTextColor(dc, win.COLORREF(mdColor(fg)))
	tr := win.RECT{Left: int32(math.Round(x * scale)), Right: int32(math.Round(right * scale)), Bottom: int32(ht)}
	flags := uint32(win.DT_SINGLELINE | win.DT_VCENTER | win.DT_END_ELLIPSIS | win.DT_NOPREFIX)
	if center {
		flags |= win.DT_CENTER
	}
	if text != "" {
		p := windows.StringToUTF16(text)
		win.DrawTextEx(dc, &p[0], -1, &tr, flags, nil)
	}
}

// Style only this application's own controls. Native edit, button, checkbox
// and combobox event handling and accessibility remain intact.
func mdStyleMain(m walk.Form) {
	on := uint32(1)
	if mdBase > 0xaaaaaa && mdText < 0x777777 {
		on = 0
	}
	h := m.Handle()
	win.SetWindowLongPtr(h, win.GWL_STYLE, win.GetWindowLongPtr(h, win.GWL_STYLE)|win.WS_CLIPCHILDREN)
	mdTitleDwm.Call(uintptr(h), 20, uintptr(unsafe.Pointer(&on)), 4)
	caption, text := uint32(mdColor(mdBase)), uint32(mdColor(mdText))
	mdTitleDwm.Call(uintptr(h), 35, uintptr(unsafe.Pointer(&caption)), 4)
	mdTitleDwm.Call(uintptr(h), 36, uintptr(unsafe.Pointer(&text)), 4)
	var style func(w walk.Widget)
	style = func(w walk.Widget) {
		switch v := w.(type) {
		case *walk.Composite:
			win.SetWindowLongPtr(v.Handle(), win.GWL_STYLE, win.GetWindowLongPtr(v.Handle(), win.GWL_STYLE)|win.WS_CLIPCHILDREN|win.WS_CLIPSIBLINGS)
			switch v.Name() {
			case "md-page":
				mdAttach(v, "surface", "page")
			case "md-card":
				mdAttach(v, "surface", "card")
			case "md-status":
				mdAttach(v, "surface", "status")
			case "md-field":
				mdAttach(v, "surface", "field")
			}
			if s := mdSkins[v.Handle()]; s != nil {
				s.roundSurface()
			}
			for i := 0; i < v.Children().Len(); i++ {
				style(v.Children().At(i))
			}
		case *walk.PushButton:
			role := v.Name()
			if role == "" {
				role = "tonal"
			}
			mdAttach(v, "button", role)
		case *walk.CheckBox:
			mdAttach(v, "check", "")
		case *walk.ComboBox:
			mdAttach(v, "combo", "")
			win.SetWindowTheme(v.Handle(), windows.StringToUTF16Ptr(desktopControlTheme()), nil)
		case *walk.TextEdit:
			v.SetTextColor(mdColor(mdText))
			mdStyleField(v)
		case *walk.LineEdit:
			v.SetTextColor(mdColor(mdText))
			mdStyleField(v)
		case *walk.CustomWidget:
			if v.Name() == localText("Уведомления") || v.Name() == localText("Передача") || v.Name() == localText("Настройки") {
				mdAttach(v, "nav", "")
			}
		}
	}
	for i := 0; i < m.Children().Len(); i++ {
		style(m.Children().At(i))
	}
}
func mdStyleField(w walk.Widget) {
	h := w.Handle()
	win.SetWindowTheme(h, windows.StringToUTF16Ptr(desktopControlTheme()), nil)
	win.SetWindowLongPtr(h, win.GWL_EXSTYLE, win.GetWindowLongPtr(h, win.GWL_EXSTYLE)&^win.WS_EX_CLIENTEDGE)
	win.SetWindowLongPtr(h, win.GWL_STYLE, win.GetWindowLongPtr(h, win.GWL_STYLE)&^win.WS_BORDER)
	win.SetWindowPos(h, 0, 0, 0, 0, 0, win.SWP_NOSIZE|win.SWP_NOMOVE|win.SWP_NOZORDER|win.SWP_NOACTIVATE|win.SWP_FRAMECHANGED)
	mdAttach(w, "field", "")
	if s := mdSkins[h]; s != nil {
		s.fieldMargins()
	}
}

func desktopControlTheme() string {
	if mdBase > 0xaaaaaa && mdText < 0x777777 {
		return "Explorer"
	}
	return "DarkMode_Explorer"
}
