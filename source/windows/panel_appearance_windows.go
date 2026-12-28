package main

import (
	"encoding/json"
	"fmt"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"
)

// Owned by the UI thread, including all paint and timer callbacks.
var appearance = defaultPanelAppearance()

func panelDuration(d time.Duration) time.Duration { return appearance.duration(d) }
func panelWork(cursor win.POINT) win.RECT {
	r := zoneWork(cursor)
	if appearance.Primary {
		r = zoneWork(win.POINT{})
	}
	if appearance.Monitor != "" {
		found := false
		for _, m := range panelMonitors() {
			if m.id == appearance.Monitor {
				r = m.work
				found = true
				break
			}
		}
		if !found {
			r = zoneWork(win.POINT{})
		}
	}
	r.Top += int32(appearance.Offset)
	return r
}

var panelMonitorDPI = windows.NewLazySystemDLL("shcore.dll").NewProc("GetDpiForMonitor")

func panelEffectiveDPI(dpi int, r win.RECT) int {
	// Resolve the target display, even before a window is moved onto it.
	if r.Right > r.Left && r.Bottom > r.Top {
		mon, _, _ := dropUser.NewProc("MonitorFromRect").Call(uintptr(unsafe.Pointer(&r)), 2)
		if mon != 0 {
			var x, y uint32
			if hr, _, _ := panelMonitorDPI.Call(mon, 0, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y))); int32(hr) == 0 && x > 0 {
				dpi = int(x)
			}
		}
	}
	return appearance.scaledDPI(max(96, dpi), int(r.Right-r.Left))
}
func panelMid(r win.RECT, dpi int) int32 {
	reserve := float64(panelReserveWidth) * float64(panelEffectiveDPI(dpi, r)) / 96
	return appearance.center(r.Left, r.Right, int32(math.Ceil(reserve)))
}
func panelPath() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Nexora", "panel-appearance.json")
}

// Render the same antialiased contour and palette used by the real panel
// into an illustrative desktop scene; no real phone data in preview.
func panelPreview(a panelAppearance, w, h, mode int) image.Image {
	w = max(1, w)
	h = max(1, h)
	bg := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := edgeTint(0x171b2d, 0x656382, float64(x+y)/float64(w+h))
			bg.SetRGBA(x, y, color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255})
		}
	}
	scale := float64(a.Scale) / 100 * .70
	cw, ch := 398., 78.
	switch mode {
	case 0:
		cw, ch = 36, 7
	case 2:
		cw, ch = float64(popupWidth), 140
	case 3:
		cw, ch = 420, 86
	case 4:
		cw, ch = 164, 58
	case 5:
		cw, ch = 416, 164
	}
	scale = min(scale, float64(w)/panelReserveWidth)
	b := edgeBuffer{make([]uint32, w*h), w, h, scale}
	reserve := panelReserveWidth * scale
	mid := float64(a.center(0, int32(w), int32(reserve))) / scale
	c := a.contour(cw, ch)
	if mode != 0 {
		a.paintSurface(b, mid, c, a.Background, 1, true)
	}
	b.capsule(mid, 3, 26, 3.5, islandGreen, 1)
	switch mode {
	case 0:
		// A thin connection mark only.
	case 4, 5:
		if mode == 5 {
			b.box(mid-140, 49, 58, 58, 12, a.button(), 1)
			b.box(mid+18, 33, 180, 8, 4, a.Text, 1)
			b.box(mid+1, 51, 146, 5, 2.5, a.muted(), 1)
			b.box(mid+8, 87, 280, 5, 2.5, a.raised(), 1)
			b.box(mid-74, 87, 115, 5, 2.5, a.Accent, 1)
			for i, k := range []string{"prev", "pause", "next"} {
				playerGlyph(b, k, mid-106+56*float64(i-1), 132, a.Text, 1)
			}
		} else {
			for i, k := range []string{"prev", "pause", "next"} {
				playerGlyph(b, k, mid+48*float64(i-1), 32, a.Text, 1)
			}
		}
	case 2:
		left := mid - cw/2
		b.box(left+76, 23, 110, 7, 3.5, a.Text, 1)
		b.box(mid+cw/2-66, 23, 88, 24, 12, a.button(), 1)
		for i := 0; i < 2; i++ {
			y := 52. + float64(i)*45
			b.box(mid, y, cw-30, 39, 12, a.raised(), 1)
			b.box(left+39, y, 24, 24, 8, a.Accent, 1)
			b.box(left+110, y-5, 95, 6, 3, a.Text, 1)
			b.box(left+126, y+7, 127, 4, 2, a.muted(), 1)
			b.box(mid+cw/2-38, y, 26, 26, 9, a.button(), 1)
		}
	case 3:
		b.box(mid-174, 40, 36, 36, 11, a.button(), 1)
		b.box(mid-174, 40, 12, 16, 4, a.Accent, 1)
		b.box(mid-45, 24, 156, 6, 3, a.Text, 1)
		b.box(mid+111, 24, 28, 6, 3, a.Text, 1)
		b.box(mid-4, 49, 275, 9, 4.5, a.button(), 1)
		b.box(mid-4-275*.14, 49, 275*.72, 9, 4.5, a.Accent, 1)
		b.box(mid+178, 40, 30, 30, 11, a.button(), 1)
	default:
		b.box(mid-164, 40, 34, 34, 11, a.button(), 1)
		b.box(mid-164, 40, 12, 12, 6, a.Accent, 1)
		b.box(mid-49, 31, 154, 6, 3, a.Text, 1)
		b.box(mid-22, 48, 208, 5, 2.5, a.muted(), 1)
		b.box(mid+148, 40, 65, 28, 14, a.button(), 1)
		b.box(mid+148, 40, 34, 5, 2.5, a.Accent, 1)
	}
	dy := a.Offset / 2
	for y := 0; y < h-dy; y++ {
		for x := 0; x < w; x++ {
			p := b.pix[y*w+x]
			alpha := float64(p>>24) / 255 * float64(a.Opacity) / 100
			base := bg.RGBAAt(x, y+dy)
			mix := func(v uint32, old uint8) uint8 {
				return uint8(min(255, float64(v)*float64(a.Opacity)/100+float64(old)*(1-alpha)+.5))
			}
			bg.SetRGBA(x, y+dy, color.RGBA{mix(p>>16&255, base.R), mix(p>>8&255, base.G), mix(p&255, base.B), 255})
		}
	}
	return bg
}

func appearanceDialog(owner *walk.MainWindow, apply func(panelAppearance, bool)) {
	a := appearance
	original := a
	committed := false
	ready := false
	restoring := false
	monitors := panelMonitors()
	names := []string{localText("Экран под курсором"), localText("Основной монитор")}
	monitorIndex := 0
	if a.Primary {
		monitorIndex = 1
	}
	for i, m := range monitors {
		names = append(names, m.label)
		if a.Monitor == m.id {
			monitorIndex = i + 2
		}
	}
	if a.Monitor != "" && monitorIndex < 2 {
		names = append(names, localText("Отключённый экран (")+a.Monitor+")")
		monitorIndex = len(names) - 1
	}
	var monitor *walk.ComboBox
	var dlg *walk.Dialog
	var pv *walk.CustomWidget
	var mode, theme *walk.ComboBox
	themeNames := make([]string, 0, len(glassPresets))
	themeIndex := 0
	for i, p := range glassPresets {
		themeNames = append(themeNames, p.name)
		if p.name == a.Theme {
			themeIndex = i
		}
	}
	var customColors [16]win.COLORREF
	var scale *walk.Slider
	var scaleValue *walk.Label
	var opacity, pos, offset, corners, speed *walk.NumberEdit
	var bg, accent, ink *walk.LineEdit

	var status *walk.Label
	var save *walk.PushButton
	read := func() (panelAppearance, bool) {
		if scale == nil || opacity == nil || pos == nil || offset == nil || corners == nil || speed == nil || bg == nil || accent == nil || ink == nil || monitor == nil {
			return a, false
		}
		v := panelAppearance{Scale: scale.Value(), Opacity: int(opacity.Value()), Position: int(pos.Value()), Offset: int(offset.Value()), Corners: int(corners.Value()), Speed: int(speed.Value()), Primary: monitor.CurrentIndex() == 1, Theme: a.Theme}
		idx := monitor.CurrentIndex()
		if idx >= 2 && idx-2 < len(monitors) {
			v.Monitor = monitors[idx-2].id
		} else if idx >= 2 {
			v.Monitor = original.Monitor
		}
		var err error
		if v.Background, err = parsePanelColor(bg.Text()); err != nil {
			return a, false
		}
		if v.Accent, err = parsePanelColor(accent.Text()); err != nil {
			return a, false
		}
		if v.Text, err = parsePanelColor(ink.Text()); err != nil {
			return a, false
		}
		return v.normalized(), true
	}
	change := func() {
		v, ok := read()
		if ok {
			a = v
			if ready && !restoring {
				apply(v, true)
			}
		}
		if scaleValue != nil {
			scaleValue.SetText(fmt.Sprintf("%d %%", a.Scale))
		}
		if status != nil {
			if ok {
				status.SetText(localText("Положение: 0 — слева, 50 — центр, 100 — справа"))
			} else {
				status.SetText(localText("Введите три цвета в формате #RRGGBB"))
			}
		}
		if save != nil {
			save.SetEnabled(ok)
		}
		if pv != nil {
			pv.Invalidate()
		}
	}
	num := func(dst **walk.NumberEdit, v, lo, hi int, suffix string) NumberEdit {
		return NumberEdit{AssignTo: dst, Value: float64(v), MinValue: float64(lo), MaxValue: float64(hi), Increment: 5, SpinButtonsVisible: true, Suffix: suffix, MinSize: Size{Width: 110}, OnValueChanged: change}
	}
	field := func(dst **walk.LineEdit, v uint32) Composite {
		pick := func() {
			if *dst == nil {
				return
			}
			rgb, err := parsePanelColor((*dst).Text())
			if err != nil {
				rgb = v
			}
			cc := win.CHOOSECOLOR{HwndOwner: dlg.Handle(), RgbResult: win.COLORREF(mdColor(rgb)), LpCustColors: &customColors, Flags: win.CC_RGBINIT | win.CC_FULLOPEN}
			cc.LStructSize = uint32(unsafe.Sizeof(cc))
			if win.ChooseColor(&cc) {
				n := uint32(cc.RgbResult)
				(*dst).SetText(panelHex((n&255)<<16 | (n & 0xff00) | (n >> 16 & 255)))
				change()
			}
		}
		return Composite{Layout: HBox{MarginsZero: true, Spacing: 4}, Children: []Widget{LineEdit{AssignTo: dst, Text: panelHex(v), MaxLength: 7, MinSize: Size{Width: 90}, OnTextChanged: change}, PushButton{Text: localText("Цвет…"), MinSize: Size{Width: 68}, OnClicked: pick}}}
	}
	label := func(t string) Label { return Label{Text: t, TextColor: mdColor(mdText)} }
	restore := func(v panelAppearance) {
		restoring = true
		a.Theme = v.Theme
		if theme != nil {
			for i, name := range themeNames {
				if name == v.Theme {
					theme.SetCurrentIndex(i)
					break
				}
			}
		}
		scale.SetValue(v.Scale)
		opacity.SetValue(float64(v.Opacity))
		pos.SetValue(float64(v.Position))
		offset.SetValue(float64(v.Offset))
		corners.SetValue(float64(v.Corners))
		speed.SetValue(float64(v.Speed))
		bg.SetText(panelHex(v.Background))
		accent.SetText(panelHex(v.Accent))
		ink.SetText(panelHex(v.Text))
		idx := 0
		if v.Primary {
			idx = 1
		}
		for i, m := range monitors {
			if m.id == v.Monitor {
				idx = i + 2
			}
		}
		monitor.SetCurrentIndex(idx)
		restoring = false
		change()
	}
	form := Dialog{AssignTo: &dlg, Title: localText("Внешний вид верхней панели"), Size: Size{Width: 580, Height: 710}, Background: SolidColorBrush{Color: mdColor(mdSurface)}, Layout: VBox{Margins: Margins{Left: 16, Top: 14, Right: 16, Bottom: 14}, Spacing: 8}, Children: []Widget{
		Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{Label{Text: localText("Предпросмотр"), TextColor: mdColor(mdText)}, HSpacer{}, ComboBox{AssignTo: &mode, Model: []string{localText("Ожидание"), localText("Уведомление"), localText("Центр уведомлений"), localText("Передача"), localText("Мини-плеер"), localText("Плеер")}, CurrentIndex: 1, MinSize: Size{Width: 185}, OnCurrentIndexChanged: change}}},
		CustomWidget{AssignTo: &pv, MinSize: Size{Width: 510, Height: 170}, MaxSize: Size{Height: 170}, PaintMode: PaintBuffered, InvalidatesOnResize: true, Paint: func(c *walk.Canvas, r walk.Rectangle) error {
			if pv == nil {
				return nil
			}
			size := pv.ClientBounds()
			bmp, err := walk.NewBitmapFromImage(panelPreview(a, size.Width, size.Height, func() int {
				if mode == nil {
					return 1
				}
				return mode.CurrentIndex()
			}()))
			if err != nil {
				return err
			}
			defer bmp.Dispose()
			return c.DrawImageStretched(bmp, size)
		}},
		Composite{Layout: Grid{Columns: 2, Spacing: 6}, Children: []Widget{
			label(localText("Размер всей панели")), Composite{Layout: HBox{MarginsZero: true, Spacing: 6}, Children: []Widget{
				Slider{AssignTo: &scale, MinValue: 80, MaxValue: 140, Value: a.Scale, LineSize: 1, PageSize: 5, Tracking: true, MinSize: Size{Width: 150}, OnValueChanged: change},
				Label{AssignTo: &scaleValue, Text: fmt.Sprintf("%d %%", a.Scale), TextColor: mdColor(mdText), MinSize: Size{Width: 52}},
			}},
			label(localText("Непрозрачность панели")), num(&opacity, a.Opacity, 45, 100, " %"),
			label(localText("Горизонтальное положение")), num(&pos, a.Position, 0, 100, " %"),
			label(localText("Отступ сверху")), num(&offset, a.Offset, 0, 32, " px"),
			label(localText("Скругления и обтекание")), num(&corners, a.Corners, 0, 100, " %"),
			label(localText("Скорость переходов")), num(&speed, a.Speed, 50, 200, " %"),
			label(localText("Цвет фона")), field(&bg, a.Background),
			label(localText("Акцент и кнопки")), field(&accent, a.Accent),
			label(localText("Основной текст")), field(&ink, a.Text),
		}},
		Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{label(localText("Экран панели")), ComboBox{AssignTo: &monitor, Model: names, CurrentIndex: monitorIndex, OnCurrentIndexChanged: change}}},
		Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{label(localText("Тема")), ComboBox{AssignTo: &theme, Model: themeNames, CurrentIndex: themeIndex, MinSize: Size{Width: 180}, OnCurrentIndexChanged: func() {
			if !ready || restoring || theme == nil {
				return
			}
			i := theme.CurrentIndex()
			if i < 0 || i >= len(themeNames) {
				return
			}
			v := applyPreset(a, themeNames[i])
			if v.Theme == "Adaptive" {
				v = systemAdaptive(v)
			}
			restore(v)
		}}}},

		Label{AssignTo: &status, TextColor: mdColor(mdMuted), Text: localText("Положение: 0 — слева, 50 — центр, 100 — справа")},
		Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{
			PushButton{Text: localText("Сбросить"), OnClicked: func() { restore(applyPreset(defaultPanelAppearance(), "Smoke")) }}, HSpacer{},
			PushButton{Text: localText("Отмена"), OnClicked: func() { dlg.Cancel() }},
			PushButton{AssignTo: &save, Name: "primary", Text: localText("Сохранить"), OnClicked: func() {
				v, ok := read()
				if !ok {
					return
				}
				if err := writePanelAppearance(panelPath(), v); err != nil {
					walk.MsgBox(dlg, "Nexora", localText("Не удалось сохранить: ")+err.Error(), walk.MsgBoxIconError)
					return
				}
				committed = true
				a = v
				dlg.Accept()
			}},
		}},
	}}
	if err := form.Create(owner); err != nil {
		walk.MsgBox(owner, "Nexora", err.Error(), walk.MsgBoxIconError)
		return
	}
	mdStyleMain(dlg)
	ready = true
	change()
	dlg.Run()
	if !committed {
		a = original
	}
	apply(a, false)
}

// Enumerate current Windows display devices; save the device name, not a list index.
type panelMonitor struct {
	id, label string
	work      win.RECT
}

var monitorResults []panelMonitor
var panelMonitorCallback = windows.NewCallback(func(h, dc, rect, param uintptr) uintptr {
	var mi struct {
		Size          uint32
		Monitor, Work win.RECT
		Flags         uint32
		Device        [32]uint16
	}
	mi.Size = uint32(unsafe.Sizeof(mi))
	if ok, _, _ := dropUser.NewProc("GetMonitorInfoW").Call(h, uintptr(unsafe.Pointer(&mi))); ok != 0 {
		id := windows.UTF16ToString(mi.Device[:])
		suffix := ""
		if mi.Flags&1 != 0 {
			suffix = localText(" · основной")
		}
		mi.Work.Top = mi.Monitor.Top
		monitorResults = append(monitorResults, panelMonitor{id, fmt.Sprintf("%s · %d × %d%s", strings.TrimPrefix(id, `\\.\`), mi.Monitor.Right-mi.Monitor.Left, mi.Monitor.Bottom-mi.Monitor.Top, suffix), mi.Work})
	}
	return 1
})

func panelMonitors() []panelMonitor {
	monitorResults = nil
	dropUser.NewProc("EnumDisplayMonitors").Call(0, 0, panelMonitorCallback, 0)
	return monitorResults
}

var panelConnection = panelConnectionState{to: 0x9ca5b8, from: 0x9ca5b8}

func panelLinkVisible() bool { return panelConnection.enabled && panelConnection.online }
func panelConnectionMark(b edgeBuffer, mid, h float64, now time.Time, reduce bool, alpha float64) {
	if panelLinkVisible() && h >= 2 {
		b.capsule(mid, min(3.5, h/2), 26, min(3.5, h), islandGreen, alpha)
	}
}

func systemAdaptive(a panelAppearance) panelAppearance {
	var color, opaque uint32
	hr, _, _ := windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmGetColorizationColor").Call(uintptr(unsafe.Pointer(&color)), uintptr(unsafe.Pointer(&opaque)))
	if int32(hr) >= 0 {
		return adaptivePreset(a, color&0xffffff)
	}
	return a
}
func loadDesktopAppearance() panelAppearance {
	path := panelPath()
	if _, err := os.Stat(path); os.IsNotExist(err) {
		legacyPath := filepath.Join(os.Getenv("LOCALAPPDATA"), "PhoneBridge", "panel-appearance.json")
		if data, e := os.ReadFile(legacyPath); e == nil && len(data) <= 8192 && json.Valid(data) {
			_ = writePanelAppearance(path, readPanelAppearance(legacyPath))
		}
	}
	a := readPanelAppearance(path)
	var saved struct{ Theme string }
	data, err := os.ReadFile(path)
	legacy := os.IsNotExist(err) || (err == nil && json.Unmarshal(data, &saved) == nil && saved.Theme == "")
	if legacy {
		a = upgradePanelAppearance(a, true)
		_ = writePanelAppearance(path, a)
	}
	if a.Theme == "Adaptive" {
		a = systemAdaptive(a)
	}
	return a
}
