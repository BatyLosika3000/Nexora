package main

import (
	"fmt"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

type dropTarget struct {
	vt      *[7]uintptr
	refs    atomic.Int32
	zone    *dropZone
	allowed bool
	kind    dropKind
}
type dropFormat struct {
	Format uint16
	Target uintptr
	Aspect uint32
	Index  int32
	Medium uint32
}
type dropMedium struct {
	Class           uint32
	Handle, Release uintptr
}

var dropUser = windows.NewLazySystemDLL("user32.dll")
var edgeMouseState = dropUser.NewProc("GetAsyncKeyState")
var dropKernel = windows.NewLazySystemDLL("kernel32.dll")
var dropShell = windows.NewLazySystemDLL("shell32.dll")
var dropOle = windows.NewLazySystemDLL("ole32.dll")
var dropURL uint16
var dropIID = comGUID("{00000122-0000-0000-C000-000000000046}")
var dropUnknown = comGUID("{00000000-0000-0000-C000-000000000046}")

func dropQuery(t *dropTarget, iid *windows.GUID, out *uintptr) uintptr {
	if iid == nil || out == nil {
		return 0x80004003
	}
	*out = 0
	if *iid != dropIID && *iid != dropUnknown {
		return 0x80004002
	}
	*out = uintptr(unsafe.Pointer(t))
	t.refs.Add(1)
	return 0
}
func dropAdd(t *dropTarget) uintptr     { return uintptr(t.refs.Add(1)) }
func dropRelease(t *dropTarget) uintptr { return uintptr(t.refs.Add(-1)) }
func formatFor(f uint16) dropFormat     { return dropFormat{Format: f, Aspect: 1, Index: -1, Medium: 1} }
func dropFormats() []uint16 {
	if dropURL != 0 {
		return []uint16{15, dropURL, 13}
	}
	return []uint16{15, 13}
}
func formatKind(f uint16) dropKind {
	if f == 15 {
		return dropFiles
	}
	if dropURL != 0 && f == dropURL {
		return dropLink
	}
	if f == 13 {
		return dropText
	}
	return dropNone
}
func queryDrop(data *desktopCOM) dropKind {
	if data == nil {
		return dropNone
	}
	for _, f := range dropFormats() {
		v := formatFor(f)
		if comMethod(data, 5, uintptr(unsafe.Pointer(&v))) == 0 {
			return formatKind(f)
		}
	}
	return dropNone
}
func dropEffect(t *dropTarget, effect *uint32) {
	if effect != nil {
		if t.allowed && !t.zone.busy {
			*effect = payloadEffect(t.kind, *effect)
		} else {
			*effect = 0
		}
	}
}
func dropEnter(t *dropTarget, data *desktopCOM, keys, point uintptr, effect *uint32) uintptr {
	t.kind = queryDrop(data)
	t.allowed = t.kind != dropNone
	t.zone.hover = t.allowed
	dropEffect(t, effect)
	if !t.zone.busy {
		if t.zone.state != "ready" {
			t.zone.started = time.Now()
			t.zone.width = 0
		}
		t.zone.reset()
		t.zone.hover = t.allowed
		t.zone.dirty = true
	}
	return 0
}
func dropOver(t *dropTarget, keys, point uintptr, effect *uint32) uintptr {
	dropEffect(t, effect)
	return 0
}
func dropLeave(t *dropTarget) uintptr {
	t.allowed = false
	t.kind = dropNone
	t.zone.hover = false
	t.zone.dirty = true
	return 0
}
func readDrop(data *desktopCOM) dropPayload {
	if data == nil {
		return dropPayload{}
	}
	for _, f := range dropFormats() {
		kind := formatKind(f)
		v := formatFor(f)
		var med dropMedium
		if comMethod(data, 3, uintptr(unsafe.Pointer(&v)), uintptr(unsafe.Pointer(&med))) != 0 {
			continue
		}
		payload := func() dropPayload {
			defer dropOle.NewProc("ReleaseStgMedium").Call(uintptr(unsafe.Pointer(&med)))
			if med.Class != 1 || med.Handle == 0 {
				return dropPayload{kind: kind, err: localText("Не удалось прочитать переносимые данные")}
			}
			if kind == dropFiles {
				proc := dropShell.NewProc("DragQueryFileW")
				count, _, _ := proc.Call(med.Handle, 0xffffffff, 0, 0)
				if count == 0 || count > 10 {
					return dropPayload{kind: kind, err: localText("Выбери от 1 до 10 файлов или папок")}
				}
				var out []string
				for i := uintptr(0); i < count; i++ {
					n, _, _ := proc.Call(med.Handle, i, 0, 0)
					if n == 0 || n > 32767 {
						return dropPayload{kind: kind, err: localText("Не удалось прочитать файл")}
					}
					b := make([]uint16, n+1)
					proc.Call(med.Handle, i, uintptr(unsafe.Pointer(&b[0])), n+1)
					out = append(out, windows.UTF16ToString(b))
				}
				return dropPayload{kind: kind, items: out}
			}
			size, _, _ := dropKernel.NewProc("GlobalSize").Call(med.Handle)
			if size < 2 || size > 65536 || size%2 != 0 {
				return dropPayload{kind: kind, err: localText("Текст слишком большой или повреждён")}
			}
			ptr := win.GlobalLock(win.HGLOBAL(med.Handle))
			if ptr == nil {
				return dropPayload{kind: kind, err: localText("Не удалось прочитать текст")}
			}
			defer win.GlobalUnlock(win.HGLOBAL(med.Handle))
			return decodeDropText(unsafe.Slice((*uint16)(ptr), int(size/2)), kind)
		}()
		// A file or link with a declared format must not be reinterpreted
		// as an arbitrary clipboard item when its data is invalid.
		if payload.kind != dropNone {
			return payload
		}
	}
	return dropPayload{}
}
func dropCommit(t *dropTarget, data *desktopCOM, keys, point uintptr, effect *uint32) uintptr {
	t.zone.hover = false
	if effect == nil {
		return 0
	}
	mask := *effect
	*effect = 0
	if t.zone.busy || mask&5 == 0 {
		return 0
	}
	p := readDrop(data)
	op := payloadEffect(p.kind, mask)
	if p.kind == dropNone || op == 0 {
		return 0
	}
	z := t.zone
	if p.err != "" {
		z.gesture = tabGesture{}
		z.complete(p.err, true, false)
		return 0
	}
	if p.kind == dropText && (z.submitText == nil || !validClipboard(p.text)) {
		return 0
	}
	if p.kind != dropText && len(p.items) == 0 {
		return 0
	}
	*effect = op
	// An OLE drop is already handled; don't let a browser tab gesture
	// start an additional URL transfer from the same mouse release.
	z.gesture = tabGesture{}
	if !z.reduce {
		z.flight = time.Now()
		z.flightHover = z.highlight
		z.flightEnter = zoneEase(z.flight.Sub(z.started).Seconds() / .25)
		z.flightLink = p.kind == dropLink
		z.flightX = int32(uint32(point))
		z.requestFrame()
	}
	if p.kind == dropText {
		z.submitText(p.text)
	} else {
		z.submit(p.items)
	}
	return 0
}

var dropVtable = [7]uintptr{syscall.NewCallback(dropQuery), syscall.NewCallback(dropAdd), syscall.NewCallback(dropRelease), syscall.NewCallback(dropEnter), syscall.NewCallback(dropOver), syscall.NewCallback(dropLeave), syscall.NewCallback(dropCommit)}

type dropZone struct {
	shadow                  shadowWindow
	cancelHover, cancelDown noticeHover
	drawSource, drawReturn  func(*edgeLayer, float64, islandFrame, float64)
	blend                   zoneBlend
	transferCard            edgeEvent

	gesture                                                        tabGesture
	tabX                                                           int32
	tabDrag                                                        bool
	tabHover                                                       bool
	flight                                                         time.Time
	flightLink                                                     bool
	transferStart                                                  time.Time
	flightX                                                        int32
	flightHover, flightEnter                                       float64
	layer                                                          edgeLayer
	motion                                                         islandMotion
	painter                                                        edgeNotice
	contour                                                        noticeContour
	cancelPressed, cancelPending                                   bool
	cancelAt                                                       time.Time
	noticeSeed                                                     func(win.RECT) (islandFrame, bool)
	noticeReturn                                                   func(win.RECT)
	returnFrame                                                    func() islandFrame
	dirty                                                          bool
	paintDPI, paintWidth                                           int
	win                                                            *walk.MainWindow
	surface                                                        *walk.CustomWidget
	light, reduce, hot                                             bool
	cancel                                                         func()
	state, caption, detail                                         string
	started, ending, last, resultAt                                time.Time
	work                                                           win.RECT
	fill, highlight                                                float64
	percent                                                        int
	transport                                                      transferTransport
	animating, queued, noticeAnimating, noticePlaying, noticeWatch atomic.Bool
	noticeTick                                                     func(time.Time)
	noticeOwnsPointer                                              func() bool
	owner                                                          *walk.MainWindow
	target                                                         *dropTarget
	handles                                                        []win.HWND
	stop, wake                                                     chan struct{}
	submit                                                         func([]string)
	submitText                                                     func(string)
	enabled, busy, hover, visible, down, moved                     bool
	point                                                          win.POINT
	width                                                          int32
	until                                                          time.Time
}

func newDropZone(owner *walk.MainWindow, submit func([]string), submitText func(string)) (*dropZone, error) {
	z := &dropZone{owner: owner, submit: submit, submitText: submitText, enabled: true, stop: make(chan struct{}), wake: make(chan struct{}, 1)}

	var motion int32 = 1
	dropUser.NewProc("SystemParametersInfoW").Call(0x1042, 0, uintptr(unsafe.Pointer(&motion)), 0)
	z.reduce = motion == 0

	z.reset()
	if e := (MainWindow{AssignTo: &z.win, Visible: false, Title: localText("Nexora · Передача"), Size: Size{Width: 482, Height: 104}, MinSize: Size{Width: 1, Height: 1}, Layout: VBox{MarginsZero: true, SpacingZero: true}, Children: []Widget{
		CustomWidget{AssignTo: &z.surface, Paint: func(*walk.Canvas, walk.Rectangle) error { return nil }, PaintMode: PaintNoErase, MinSize: Size{Width: 1, Height: 1}},
	}}).Create(); e != nil {

		return nil, e
	}
	z.surface.MouseDown().Attach(func(x, y int, b walk.MouseButton) {
		if b == walk.LeftButton && z.busy && z.cancel != nil && z.hit(x, y) {
			z.cancelPressed = true
			z.cancelAt = time.Now()
			z.dirty = true
			z.requestFrame()
		}
	})
	z.surface.MouseUp().Attach(func(x, y int, b walk.MouseButton) {
		if b == walk.LeftButton && z.cancelPressed {
			z.cancelPressed = false
			z.cancelPending = z.busy && z.hit(x, y)
			z.cancelAt = time.Now()
			z.dirty = true
			z.requestFrame()
		}
	})

	h := z.win.Handle()
	ex := win.GetWindowLongPtr(h, win.GWL_EXSTYLE)
	win.SetWindowLongPtr(h, win.GWL_EXSTYLE, (ex|win.WS_EX_TOOLWINDOW|win.WS_EX_LAYERED|0x08000000)&^win.WS_EX_APPWINDOW)
	style := win.GetWindowLongPtr(h, win.GWL_STYLE) &^ (win.WS_CAPTION | win.WS_THICKFRAME | win.WS_MAXIMIZEBOX | win.WS_MINIMIZEBOX | win.WS_SYSMENU)
	win.SetWindowLongPtr(h, win.GWL_STYLE, style|win.WS_POPUP)
	corner := uint32(1)
	windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute").Call(uintptr(h), 33, uintptr(unsafe.Pointer(&corner)), 4)
	win.SetWindowPos(h, win.HWND_TOPMOST, 0, 0, 0, 0, win.SWP_NOSIZE|win.SWP_NOMOVE|win.SWP_NOACTIVATE|win.SWP_FRAMECHANGED)
	r, _, _ := dropOle.NewProc("OleInitialize").Call(0)
	if e := hresult("OLE", r); e != nil {
		z.win.Dispose()
		return nil, e
	}
	str, _ := windows.UTF16PtrFromString("UniformResourceLocatorW")
	num, _, _ := dropUser.NewProc("RegisterClipboardFormatW").Call(uintptr(unsafe.Pointer(str)))
	dropURL = uint16(num)
	z.target = &dropTarget{vt: &dropVtable, zone: z}
	z.target.refs.Store(1)
	for _, window := range []win.HWND{h, z.surface.Handle()} {
		r, _, _ := dropOle.NewProc("RegisterDragDrop").Call(uintptr(window), uintptr(unsafe.Pointer(z.target)))
		if int32(r) >= 0 {
			z.handles = append(z.handles, window)
		}
	}
	if len(z.handles) == 0 {
		dropOle.NewProc("OleUninitialize").Call()
		z.win.Dispose()
		return nil, fmt.Errorf("%s", localText("Не удалось зарегистрировать Drop Zone"))
	}
	z.win.Closing().Attach(func(prevent *bool, reason walk.CloseReason) { *prevent = true; z.hide() })
	go z.frameLoop(owner)
	return z, nil
}
func (z *dropZone) wakeLoop() {
	select {
	case z.wake <- struct{}{}:
	default:
	}
}
func (z *dropZone) requestFrame() {
	if !z.animating.Swap(true) {
		z.wakeLoop()
	}
}
func (z *dropZone) requestNotice() {
	if !z.noticeAnimating.Swap(true) {
		z.wakeLoop()
	}
}
func (z *dropZone) frameLoop(owner *walk.MainWindow) {
	tick := time.NewTimer(45 * time.Millisecond)
	defer tick.Stop()
	var last time.Time
	held := false
	for {
		requested := false
		select {
		case <-z.stop:
			return
		case <-z.wake:
			requested = true
		case <-tick.C:
		}
		key, _, _ := edgeMouseState.Call(1)
		down := key&0x8000 != 0
		moving := z.animating.Load() || z.noticeAnimating.Load()
		watching := z.noticeWatch.Load() || z.noticePlaying.Load()
		// Only the inexpensive key check runs while the dock is at rest.
		// Always deliver both edges of a drag and wake on a native pointer event.
		if requested || moving || watching || down || held || time.Since(last) >= 230*time.Millisecond {
			if z.queued.CompareAndSwap(false, true) {
				held = down
				last = time.Now()
				owner.Synchronize(func() {
					z.queued.Store(false)
					select {
					case <-z.stop:
						return
					default:
						z.tick()
					}
				})
			}
		}
		delay := 60 * time.Millisecond
		if watching {
			delay = 40 * time.Millisecond
		}
		if z.noticePlaying.Load() {
			delay = 32 * time.Millisecond
		}
		if down {
			delay = 12 * time.Millisecond
		}
		if moving {
			before := time.Now()
			hr, _, _ := edgeFlush.Call()
			delay = 0
			if int32(hr) < 0 || time.Since(before) < 2*time.Millisecond {
				delay = 12 * time.Millisecond
			}
		}
		tick.Reset(delay)
	}
}
func (z *dropZone) stopTimer() {
	select {
	case <-z.stop:
	default:
		close(z.stop)
	}
}
func (z *dropZone) close() {
	z.stopTimer()
	z.shadow.close()
	z.layer.free()
	z.painter.mask.free()
	z.painter.textMask.free()
	z.painter.freeFonts()
	for _, h := range z.handles {
		dropOle.NewProc("RevokeDragDrop").Call(uintptr(h))
	}
	dropOle.NewProc("OleUninitialize").Call()
	z.win.Dispose()

}
func droppedLink(path string) string {
	if validLink(path) {
		return path
	}
	if strings.EqualFold(filepath.Ext(path), ".url") {
		if info, e := os.Stat(path); e == nil && info.Size() < 16384 {
			if b, e := os.ReadFile(path); e == nil {
				for _, l := range strings.Split(string(b), "\n") {
					l = strings.TrimSpace(l)
					if strings.HasPrefix(l, "URL=") && validLink(l[4:]) {
						return l[4:]
					}
				}
			}
		}
	}
	return ""
}

func (z *dropZone) reset() {
	z.resultAt = time.Time{}
	z.state = "ready"
	z.caption = localText("Отправить на телефон")
	z.detail = localText("Файл, папка, ссылка или текст")
	z.percent = -1
	z.transport = transportUnknown
	z.fill = 0
	z.hot = false
	z.cancelPending = false
	z.cancelPressed = false
}
func (z *dropZone) begin(item string, i, n int) {
	if i == 1 {
		z.transferStart = time.Now()
	}
	z.reset()
	z.busy = true
	z.state = "busy"
	z.caption = filepath.Base(item)
	if validLink(item) {
		z.caption = localText("Ссылка на телефон")
	}
	if n > 1 {
		z.caption = fmt.Sprintf(localText("%d из %d  ·  %s"), i, n, z.caption)
	}
	z.detail = localText("Подготовка…")
	z.show()
}
func (z *dropZone) beginText() {
	z.begin(localText("Буфер обмена"), 1, 1)
	z.caption = localText("Текст в буфер телефона")
	z.report(localText("Передаю текст по Bluetooth…"))
}
func (z *dropZone) complete(msg string, failed, cancelled bool) {
	z.busy = false
	z.state = "done"
	z.detail = z.caption
	z.caption = localText("Получено телефоном")
	z.percent = 100
	if failed {
		z.state = "error"
		z.caption = localText("Не удалось передать")
		z.detail = msg
		z.percent = -1
		if cancelled {
			z.state = "cancel"
			z.caption = localText("Передача отменена")
			z.detail = localText("Очередь остановлена")
		}
	}
	z.resultAt = time.Now()
	if !z.flight.IsZero() {
		z.resultAt = z.resultAt.Add(max(time.Duration(0), time.Until(z.flight.Add(zoneFlightDuration*86/100))))
	}
	z.ending = time.Time{}
	z.until = z.resultAt.Add(1550 * time.Millisecond)
	if failed && !cancelled {
		z.until = z.resultAt.Add(2400 * time.Millisecond)
	}
	z.animating.Store(!z.reduce)
	z.wakeLoop()
	z.dirty = true
}
func (z *dropZone) report(msg string) {
	z.percent, z.detail = zoneProgress(msg)
	z.transport = zoneTransport(z.transport, msg)
	if !z.visible {
		z.show()
	}
	z.dirty = true
}
func (z *dropZone) hit(x, y int) bool {
	w := z.paintWidth
	if z.paintDPI <= 0 || !z.flight.IsZero() {
		return false
	}
	x = x * 96 / z.paintDPI
	y = y * 96 / z.paintDPI
	if !z.busy {
		return false
	}
	return x >= w/2+156 && x <= w/2+194 && y >= 15 && y <= 70 && z.contour.hit(float64(x-w/2), float64(y), 0)
}
func zoneWork(p win.POINT) win.RECT {
	mon, _, _ := dropUser.NewProc("MonitorFromPoint").Call(uintptr(uint64(uint32(p.X))|uint64(uint32(p.Y))<<32), 2)
	var mi struct {
		Size          uint32
		Monitor, Work win.RECT
		Flags         uint32
	}
	mi.Size = uint32(unsafe.Sizeof(mi))
	dropUser.NewProc("GetMonitorInfoW").Call(mon, uintptr(unsafe.Pointer(&mi)))
	mi.Work.Top = mi.Monitor.Top
	return mi.Work
}
func (z *dropZone) show() {
	now := time.Now()
	z.until = now.Add(5 * time.Second)
	z.ending = time.Time{}
	if !z.visible {
		var p win.POINT
		win.GetCursorPos(&p)
		z.work = panelWork(p)
		z.motion.seed(islandFrame{})
		z.blend = zoneBlend{}
		z.drawSource = nil
		if z.noticeSeed != nil {
			if f, ok := z.noticeSeed(z.work); ok {
				z.motion.seed(f)
			}
		}
		z.visible = true
		z.started = now
		z.last = now
		z.highlight = 0
		z.width = 0
	}
	z.animating.Store(!z.reduce)
	z.wakeLoop()
	z.dirty = true
	z.frame(now)
}
func (z *dropZone) hide() {
	z.drawSource = nil
	z.transferCard = edgeEvent{}
	z.visible = false
	z.flight = time.Time{}
	z.hover = false
	z.animating.Store(false)
	z.width = 0
	z.motion.seed(islandFrame{})
	if z.noticeReturn != nil {
		z.noticeReturn(z.work)
	}
	z.shadow.hide()
	win.ShowWindow(z.win.Handle(), win.SW_HIDE)
}
func (z *dropZone) frame(now time.Time) {
	age := now.Sub(z.started).Seconds()
	dt := now.Sub(z.last).Seconds()
	z.last = now
	a := 1.
	if z.cancelPending && (z.reduce || now.Sub(z.cancelAt) >= 90*time.Millisecond) {
		z.cancelPending = false
		if z.busy && z.cancel != nil {
			z.cancel()
		}
	}
	dur := panelDuration(islandOpen)
	targetFrame := islandFrame{W: 144, H: 42, Card: 1}
	if z.hover || z.tabHover {
		targetFrame.W = 164
		dur = panelDuration(islandExpand)
	}
	if z.busy {
		targetFrame = transferFrame()
		dur = panelDuration(islandOpen)
	}
	if !z.resultAt.IsZero() {
		if now.Before(z.resultAt) {
			targetFrame = transferFrame()
		} else {
			targetFrame = islandFrame{W: 114, H: 42, Card: 1}
			dur = panelDuration(islandResult)
		}
	}
	if !z.ending.IsZero() {
		targetFrame = dockFrame(panelCompactFrame(0, 0, panelLinkVisible()))
		if z.returnFrame != nil {
			targetFrame = z.returnFrame()
		}
		dur = panelDuration(islandClose)
	}
	stage := zoneReady
	switch {
	case !z.ending.IsZero():
		stage = zoneReturn
	case !z.resultAt.IsZero() && !now.Before(z.resultAt):
		stage = zoneOutcome
	case z.busy || !z.resultAt.IsZero():
		stage = zoneProgressCard
	}
	if z.busy {
		body := ""
		if z.percent >= 0 {
			body = fmt.Sprintf("%d%%", z.percent)
		}
		z.transferCard = edgeEvent{Note: Note{App: "Nexora", Title: z.caption, Body: body}, status: true, progress: true}
	}
	z.blend.set(now, stage, dur, z.reduce)
	_, fading := z.blend.sample(now)
	z.motion.retarget(now, targetFrame, dur, z.reduce)
	_, shapeMoving := z.motion.sample(now)
	if !z.ending.IsZero() && !shapeMoving && !fading {
		z.hide()
		return
	}
	target := 0.
	if (z.hover || z.tabHover) && !z.busy {
		target = 1
	}
	z.highlight = zoneInterpolate(z.highlight, target, dt)
	if z.percent >= 0 {
		old := z.fill
		z.fill = zoneInterpolate(z.fill, float64(z.percent)/100, dt)
		if old != z.fill {
			z.dirty = true
		}
	}
	if z.reduce {
		a = 1
		z.highlight = target
		z.fill = float64(max(0, z.percent)) / 100
	}
	scale := float64(panelEffectiveDPI(z.win.DPI(), z.work)) / 96
	if scale <= 0 {
		scale = 1
	}
	flying := !z.flight.IsZero()
	if flying && now.Sub(z.flight) >= zoneFlightDuration*86/100 {
		z.flight = time.Time{}
		flying = false
		z.started = now
		age = 0
	}
	z.cancelHover.set(now, z.hot && z.busy, z.reduce)
	z.cancelDown.set(now, z.cancelPressed || z.cancelPending, z.reduce)
	hover, hoverMoving := z.cancelHover.amount(now, z.reduce)
	down, downMoving := z.cancelDown.amount(now, z.reduce)
	z.painter.controlHover, z.painter.controlPress = hover, down
	animated := !z.reduce && (hoverMoving || downMoving || panelConnection.moving(now, z.reduce) || shapeMoving || fading || z.cancelPending || z.cancelPressed && now.Sub(z.cancelAt) < 90*time.Millisecond || flying || (!z.resultAt.IsZero() && now.Sub(z.resultAt) < panelDuration(islandResult)) || age < .30 || !z.ending.IsZero() || z.highlight != target || z.busy && z.percent < 0 || z.percent >= 0 && z.fill != float64(z.percent)/100)
	changed := z.animating.Swap(animated)
	if animated || changed || z.dirty || z.width == 0 || z.paintDPI != int(scale*96) {
		z.dirty = false
		z.render(now, scale, a)
	}
}
func (z *dropZone) tick() {
	now := time.Now()
	if z.noticeTick != nil {
		defer z.noticeTick(now)
	}
	var p win.POINT
	win.GetCursorPos(&p)
	if z.busy || !z.flight.IsZero() {
		local := p
		win.ScreenToClient(z.surface.Handle(), &local)
		hot := z.hit(int(local.X), int(local.Y))
		if hot != z.hot {
			z.hot = hot
			z.dirty = true
		}
		z.down = false
		z.frame(now)
		return
	}
	if z.noticeOwnsPointer != nil && z.noticeOwnsPointer() {
		z.down = false
		z.moved = false
		z.tabDrag = false
		z.tabHover = false
		return
	}
	key, _, _ := edgeMouseState.Call(1)
	if key&0x8000 == 0 {
		if z.enabled && z.down && z.tabDrag && z.moved && z.visible && z.state == "ready" && z.ending.IsZero() {
			scale := float64(panelEffectiveDPI(z.win.DPI(), z.work)) / 96
			dx := float64(p.X-panelMid(z.work, z.win.DPI())) / scale
			dy := float64(p.Y-z.work.Top) / scale
			if math.Abs(dx) <= 104+14*z.highlight && dy >= 0 && dy <= 42 {
				z.gesture.release = now
				z.tabX = p.X
			}
		}
		z.tabDrag = false
		z.down = false
		z.moved = false
	} else if !z.down {
		z.point = p
		z.tabDrag = chromeWindow()
		z.gesture = tabGesture{start: now}
		z.down = true
	} else if math.Abs(float64(z.point.X-p.X))+math.Abs(float64(z.point.Y-p.Y)) > 14 {
		z.moved = true
	}
	z.tabHover = false
	near := false
	if z.enabled && z.moved {
		r := panelWork(p)
		middle := panelMid(r, z.win.DPI())
		near = edgeNear(p.X-middle, p.Y-r.Top, panelEffectiveDPI(z.win.DPI(), r))
		if near && z.tabDrag {
			factor := float64(panelEffectiveDPI(z.win.DPI(), r)) / 96
			z.tabHover = math.Abs(float64(p.X-middle)) <= (104+14*z.highlight)*factor && float64(p.Y-r.Top) <= 42*factor
		}
		if near && (!z.visible || z.state != "ready") {
			z.reset()
			z.show()
		}
		if near {
			if z.work != r {
				z.dirty = true
			}
			z.work = r
			if !z.ending.IsZero() {
				z.dirty = true
			}
			z.ending = time.Time{}
			z.until = now.Add(160 * time.Millisecond)
		}
	}
	if z.visible {
		if !near && !z.hover && now.After(z.until) && z.ending.IsZero() {
			z.ending = now
		}
		z.frame(now)
	}
}
