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
	w          walk.Widget
	kind, role string
	hover      bool
	layer      edgeLayer

	listBrush win.HBRUSH
}

var mdSkins = map[win.HWND]*mdSkin{}
var mdComctl = windows.NewLazySystemDLL("comctl32.dll")
var mdSetSubclass = mdComctl.NewProc("SetWindowSubclass")
var mdDefSubclass = mdComctl.NewProc("DefSubclassProc")
var mdRemoveSubclass = mdComctl.NewProc("RemoveWindowSubclass")

// LPARAM is an integer for many messages. Keep its native representation
// and copy only the fields defined by the two Win32 structure messages.
var mdCopyField = dropKernel.NewProc("RtlMoveMemory")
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
	case win.BCM_GETIDEALSIZE:
		if s.kind == "check" && lParam != 0 {
			result := mdNativeDefault(hwnd, msg, wParam, lParam)
			var size win.SIZE
			mdCopyField.Call(uintptr(unsafe.Pointer(&size)), lParam, unsafe.Sizeof(size))
			dpi := int32(max(96, int(win.GetDpiForWindow(hwnd))))
			size.CX = max(size.CX+42*dpi/96, 295*dpi/96)
			size.CY = max(size.CY, 34*dpi/96)
			mdCopyField.Call(lParam, uintptr(unsafe.Pointer(&size)), unsafe.Sizeof(size))
			return result
		}
	case win.WM_WINDOWPOSCHANGING:
		if s.kind == "surface" && lParam != 0 {
			address := lParam + unsafe.Offsetof(win.WINDOWPOS{}.Flags)
			var flags uint32
			mdCopyField.Call(uintptr(unsafe.Pointer(&flags)), address, unsafe.Sizeof(flags))
			if flags&win.SWP_NOCOPYBITS == 0 {
				flags |= win.SWP_NOCOPYBITS
				mdCopyField.Call(address, uintptr(unsafe.Pointer(&flags)), unsafe.Sizeof(flags))
			}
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
	case win.WM_CTLCOLORLISTBOX, win.WM_CTLCOLOREDIT, win.WM_CTLCOLORSTATIC:
		// Read-only and disabled fields receive WM_CTLCOLORSTATIC on the parent.
		if (s.kind == "combo" && msg == win.WM_CTLCOLORLISTBOX) || (s.kind == "surface" && s.role == "field" && msg != win.WM_CTLCOLORLISTBOX) {
			if s.listBrush == 0 {
				b, _, _ := mdGdi.NewProc("CreateSolidBrush").Call(uintptr(mdColor(mdField)))
				s.listBrush = win.HBRUSH(b)
			}
			if s.listBrush != 0 {
				color := mdText
				if lParam != 0 && !win.IsWindowEnabled(win.HWND(lParam)) {
					color = mdDisabled
				}
				win.SetTextColor(win.HDC(wParam), win.COLORREF(mdColor(color)))
				win.SetBkColor(win.HDC(wParam), win.COLORREF(mdColor(mdField)))
				return uintptr(s.listBrush)
			}
		}
	case win.WM_PAINT:
		if s.kind == "surface" || s.kind == "slider" || s.kind == "button" || s.kind == "check" || s.kind == "combo" {
			var ps win.PAINTSTRUCT
			dc := win.BeginPaint(hwnd, &ps)
			if dc != 0 {
				s.paint(dc)
			}
			win.EndPaint(hwnd, &ps)
			return 0
		}
	case win.WM_PRINTCLIENT:
		if s.kind == "surface" || s.kind == "slider" || s.kind == "button" || s.kind == "check" || s.kind == "combo" {
			s.paint(win.HDC(wParam))
			return 0
		}
	case win.WM_ERASEBKGND:
		if s.kind == "surface" || s.kind == "slider" || s.kind == "button" || s.kind == "check" || s.kind == "combo" {
			return 1
		}
	}
	out := mdNativeDefault(hwnd, msg, wParam, lParam)
	switch msg {
	case win.WM_SIZE, win.WM_DPICHANGED, win.WM_SHOWWINDOW:
		if s.kind == "field" {
			s.fieldMargins()
		}
		win.InvalidateRect(hwnd, nil, false)
	case win.TBM_SETPOS, win.WM_ENABLE, win.WM_SETFOCUS, win.WM_KILLFOCUS, win.WM_LBUTTONDOWN, win.WM_LBUTTONUP, win.WM_KEYDOWN, win.WM_KEYUP, win.WM_SETTEXT, win.BM_SETSTATE, win.BM_SETCHECK, win.CB_SETCURSEL, win.CB_RESETCONTENT:
		win.InvalidateRect(hwnd, nil, false)
	}
	return out
}
func (s *mdSkin) paintSurface(dc win.HDC, w, h int, scale float64) {
	if w <= 0 || h <= 0 {
		return
	}
	b := &s.layer
	if b.w != w || b.h != h || b.scale != scale {
		if !b.prepare(w, h, scale) {
			return
		}
		base := mdSurface
		if bg, ok := s.w.Background().(*walk.SolidColorBrush); ok {
			base = mdRGB(bg.Color())
		}
		b.desktopSurface(s.role, mdParentColor(s.w), base, mdPrimary)
	}
	win.BitBlt(dc, 0, 0, int32(w), int32(h), b.dc, 0, 0, win.SRCCOPY)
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
	if s.kind == "surface" {
		s.paintSurface(dc, w, ht, scale)
		return
	}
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
	pressed := false
	if s.kind == "button" || s.kind == "check" {
		pressed = win.SendMessage(h, win.BM_GETSTATE, 0, 0)&win.BST_PUSHED != 0
	}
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
		if s.role == "primary" && enabled {
			end := uint32(0xa895ff)
			if mdOnPrimary > 0xaaaaaa {
				end = 0x6045ad
			}
			b.primaryWash(bg, end)
		}
	case *walk.Slider:
		var thumb win.RECT
		win.SendMessage(h, win.WM_USER+25, 0, uintptr(unsafe.Pointer(&thumb))) // TBM_GETTHUMBRECT
		pos := float64(thumb.Left+thumb.Right) / 2 / scale
		if thumb.Right <= thumb.Left {
			pos = 9 + (W-18)*float64(v.Value()-v.MinValue())/float64(max(1, v.MaxValue()-v.MinValue()))
		}
		pos = max(7, min(W-7, pos))
		b.box(W/2, H/2, W-14, 4, 2, edgeTint(parent, mdText, .18), 1)
		b.box((pos+7)/2, H/2, pos-7, 4, 2, mdPrimary, 1)
		if focus || s.hover {
			b.box(pos, H/2, 20, 20, 10, mdPrimary, .22)
		}
		b.box(pos, H/2, 13, 13, 6.5, mdPrimary, 1)
		b.box(pos, H/2, 5, 5, 2.5, parent, 1)
	case *walk.CheckBox:
		text = v.Text()
		x = 46
		if !enabled {
			fg = mdDisabled
		}
		if s.hover || focus {
			b.box(W/2, H/2, W-2, H-2, 12, edgeTint(parent, mdText, .06), 1)
		}
		// Keep the native checkbox for tab order, keyboard and accessibility.
		track, knob, cx := edgeTint(parent, mdText, .22), mdText, 10.
		if v.Checked() {
			track, knob, cx = mdPrimary, mdOnPrimary, 25
		}
		if focus {
			b.box(17.5, H/2, 35, 23, 11.5, mdPrimary, .48)
		}
		b.box(17.5, H/2, 33, 19, 9.5, track, 1)
		b.box(cx, H/2, 13, 13, 6.5, knob, 1)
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
	// Walk paints the client composite separately from the top-level HWND.
	// Its background must never overwrite the newly visible page.
	if root := m.AsContainerBase(); root != nil {
		client := root.Handle()
		win.SetWindowLongPtr(client, win.GWL_STYLE, win.GetWindowLongPtr(client, win.GWL_STYLE)|win.WS_CLIPCHILDREN)
	}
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

			for i := 0; i < v.Children().Len(); i++ {
				style(v.Children().At(i))
			}
		case *walk.Slider:
			mdAttach(v, "slider", "")
			v.ValueChanged().Attach(func() { v.Invalidate() })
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
