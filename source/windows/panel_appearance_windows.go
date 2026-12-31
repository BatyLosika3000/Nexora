package main

import (
	"encoding/json"
	"fmt"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"math"
	"os"
	"path/filepath"
	"strconv"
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

func panelEffectiveDPI(dpi int, r win.RECT) int { return panelDPIFor(dpi, r, 3) }
func panelDPIFor(dpi int, r win.RECT, mode int) int {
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
	return appearance.forMode(mode).scaledDPI(max(96, dpi), int(r.Right-r.Left))
}
func panelMid(r win.RECT, dpi int) int32 { return panelMidFor(r, dpi, 3) }
func panelMidFor(r win.RECT, dpi, mode int) int32 {
	reserve := float64(panelReserveWidth) * float64(panelDPIFor(dpi, r, mode)) / 96
	return appearance.center(r.Left, r.Right, int32(math.Ceil(reserve)))
}
func panelPath() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Nexora", "panel-appearance.json")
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
	var scale, opacity, pos, offset, corners, speed *walk.Slider
	var invalid [6]bool
	var valueEdits [6]*walk.LineEdit
	var syncing bool
	var bg, accent, ink *walk.LineEdit

	var status *walk.Label
	var save *walk.PushButton
	read := func() (panelAppearance, bool) {
		if scale == nil || opacity == nil || pos == nil || offset == nil || corners == nil || speed == nil || bg == nil || accent == nil || ink == nil || monitor == nil {
			return a, false
		}
		v := panelAppearance{dockStyle: a.dockStyle, Floating: a.Floating, Scale: scale.Value(), Opacity: int(opacity.Value()), Position: int(pos.Value()), Offset: int(offset.Value()), Corners: int(corners.Value()), Speed: int(speed.Value()), Primary: monitor.CurrentIndex() == 1, Theme: a.Theme}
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
		for _, bad := range invalid {
			if bad {
				return v, false
			}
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
		if status != nil {
			if ok {
				status.SetText(localText("Положение: 0 — слева, 50 — центр, 100 — справа"))
			} else {
				status.SetText(localText("Проверь значения ползунков и цвета #RRGGBB"))
			}
		}
		if save != nil {
			save.SetEnabled(ok)
		}
		if pv != nil {
			pv.Invalidate()
		}
	}
	number := func(i int, dst **walk.Slider, v, low, high int, unit string) Composite {
		update := func() {
			if syncing || *dst == nil || valueEdits[i] == nil {
				return
			}
			syncing = true
			invalid[i] = false
			valueEdits[i].SetText(strconv.Itoa((*dst).Value()))
			syncing = false
			change()
		}
		edit := func() {
			if syncing || *dst == nil || valueEdits[i] == nil {
				return
			}
			val, err := strconv.Atoi(strings.TrimSpace(valueEdits[i].Text()))
			invalid[i] = err != nil || val < low || val > high
			if !invalid[i] {
				syncing = true
				(*dst).SetValue(val)
				syncing = false
			}
			change()
		}
		return row(Slider{AssignTo: dst, MinValue: low, MaxValue: high, Value: v, LineSize: 1, PageSize: 5, Tracking: true, MinSize: Size{Width: 126, Height: 25}, StretchFactor: 5, OnValueChanged: update},
			desktopEdit(LineEdit{AssignTo: &valueEdits[i], Text: strconv.Itoa(v), MaxLength: 3, OnTextChanged: edit, ToolTipText: fmt.Sprintf("%d – %d", low, high)}, 66), Label{Text: unit, TextColor: mdColor(mdMuted), MinSize: Size{Width: 20}})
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
		return Composite{Layout: HBox{MarginsZero: true, Spacing: 4}, Children: []Widget{desktopEdit(LineEdit{AssignTo: dst, Text: panelHex(v), MaxLength: 7, OnTextChanged: change}, 0), PushButton{Text: localText("Цвет…"), MinSize: Size{Width: 92, Height: 30}, MaxSize: Size{Width: 100}, OnClicked: pick}}}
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
		opacity.SetValue(v.Opacity)
		pos.SetValue(v.Position)
		offset.SetValue(v.Offset)
		corners.SetValue(v.Corners)
		speed.SetValue(v.Speed)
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
	form := Dialog{AssignTo: &dlg, Title: localText("Внешний вид верхней панели"), Size: Size{Width: 640, Height: 684}, Background: SolidColorBrush{Color: mdColor(mdBase)}, Layout: VBox{Margins: Margins{Left: 16, Top: 14, Right: 16, Bottom: 14}, Spacing: 8}, Children: []Widget{
		Composite{Layout: HBox{MarginsZero: true}, Children: []Widget{Label{Text: localText("Предпросмотр"), TextColor: mdColor(mdText)}, HSpacer{}, ComboBox{AssignTo: &mode, Model: []string{localText("Ожидание"), localText("Уведомление"), localText("Центр уведомлений"), localText("Передача"), localText("Мини-плеер"), localText("Плеер")}, CurrentIndex: 1, MinSize: Size{Width: 185}, OnCurrentIndexChanged: change}}},
		CustomWidget{AssignTo: &pv, MinSize: Size{Width: 510, Height: 118}, MaxSize: Size{Height: 118}, PaintMode: PaintBuffered, InvalidatesOnResize: true, Paint: func(c *walk.Canvas, r walk.Rectangle) error {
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
		Composite{Name: "md-page", Background: SolidColorBrush{Color: mdColor(mdSurface)}, Layout: Grid{Columns: 2, Margins: Margins{Left: 16, Right: 16, Top: 14, Bottom: 14}, Spacing: 5}, Children: []Widget{
			label(localText("Размер всей панели")), number(0, &scale, a.Scale, 50, 140, "%"),
			label(localText("Непрозрачность панели")), number(1, &opacity, a.Opacity, 45, 100, "%"),
			label(localText("Горизонтальное положение")), number(2, &pos, a.Position, 0, 100, "%"),
			label(localText("Отступ сверху")), number(3, &offset, a.Offset, 0, 32, "px"),
			label(localText("Скругления и обтекание")), number(4, &corners, a.Corners, 0, 100, "%"),
			label(localText("Скорость переходов")), number(5, &speed, a.Speed, 50, 200, "%"),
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
			PushButton{MinSize: Size{Width: 100, Height: 32}, Text: localText("Сбросить"), OnClicked: func() { restore(orbitDefault()) }}, HSpacer{},
			PushButton{MinSize: Size{Width: 98, Height: 32}, Text: localText("Отмена"), OnClicked: func() { dlg.Cancel() }},
			PushButton{MinSize: Size{Width: 116, Height: 32}, AssignTo: &save, Name: "primary", Text: localText("Сохранить"), OnClicked: func() {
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

// These snapshots and the native compositor belong to the UI thread.
var dockPhone phoneSnapshot

func phoneShown() bool {
	return appearance.PhoneItems != "" && (dockPhone.Online || appearance.PhoneOffline)
}
func panelLinkVisible() bool {
	return panelConnection.enabled && panelConnection.online || phoneShown()
}
func dockFrame(f islandFrame) islandFrame { return appearance.widgetFrame(f, phoneShown()) }
func panelConnectionMark(b edgeBuffer, mid, h float64, now time.Time, reduce bool, alpha float64) {
	if panelConnection.enabled && panelConnection.online && h >= 2 {
		appearance.mark(b, mid, h, alpha)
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
		if os.IsNotExist(err) {
			a = orbitDefault()
		} else {
			a = upgradePanelAppearance(a, true)
		}
		_ = writePanelAppearance(path, a)
	}
	if a.Theme == "Adaptive" {
		a = systemAdaptive(a)
	}
	return a
}

// Give all edit controls a fully painted parent, including read-only fields.
func desktopEdit(edit LineEdit, width int) Composite {
	field := SolidColorBrush{Color: mdColor(mdField)}
	edit.Background = field
	edit.TextColor = mdColor(mdText)
	edit.MinSize = Size{Width: 42}
	if width == 0 {
		edit.MinSize.Width = 86
	}
	return Composite{Name: "md-field", Background: field, MinSize: Size{Width: width}, MaxSize: Size{Width: width}, Layout: VBox{Margins: Margins{Left: 6, Right: 6, Top: 5, Bottom: 5}, SpacingZero: true}, Children: []Widget{edit}}
}
