package main

import (
	"fmt"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

type panelGPU struct {
	handle, draw, release uintptr
	contour               noticeContour
	scale                 float64
}

func (g *panelGPU) close() {
	if g.handle != 0 {
		syscall.SyscallN(g.release, g.handle)
	}
	*g = panelGPU{}
}
func (g *panelGPU) open(h win.HWND) bool {
	if _, err := loadRadio(); err != nil {
		return false
	}
	open, _ := windows.GetProcAddress(nativeModule, "NX_Open")
	g.draw, _ = windows.GetProcAddress(nativeModule, "NX_Draw")
	g.release, _ = windows.GetProcAddress(nativeModule, "NX_Close")
	if open == 0 || g.draw == 0 || g.release == 0 {
		return false
	}
	g.handle, _, _ = syscall.SyscallN(open, uintptr(h))
	return g.handle != 0
}
func softwareFlag() string { return filepath.Join(filepath.Dir(panelPath()), "software-renderer.flag") }
func (e *edgeNotice) switchRenderer(enable bool) bool {
	if enable == (e.gpu.handle != 0) {
		return true
	}
	style := uint32(win.WS_EX_LAYERED)
	if enable {
		style = 0x00200000
	} // WS_EX_NOREDIRECTIONBITMAP
	next := e.makePanelWindow(style)
	if next == 0 {
		return false
	}
	if enable && !e.gpu.open(next) {
		delete(noticeWindows, next)
		win.DestroyWindow(next)
		return false
	}
	if !enable {
		e.gpu.close()
	}
	e.shadow.hide()
	old := e.hwnd
	var r win.RECT
	if win.GetWindowRect(old, &r) {
		win.SetWindowPos(next, win.HWND_TOPMOST, r.Left, r.Top, 0, 0, win.SWP_NOSIZE|win.SWP_NOACTIVATE)
	}
	if captured, _, _ := dropUser.NewProc("GetCapture").Call(); win.HWND(captured) == old {
		win.ReleaseCapture()
		e.press = noticePress{}
		e.pressed = nil
	}
	e.hwnd = next
	delete(noticeWindows, old)
	win.DestroyWindow(old)
	e.dirty = true
	e.stats = renderStats{}
	return true
}
func (e *edgeNotice) presentGPU(f *gpuFrame, dst win.POINT, c noticeContour, s float64) bool {
	g := &e.gpu
	if c != g.contour || s != g.scale {
		if !setPanelBands(e.hwnd, outerBands(int(f.W), int(f.H), s, c), int32(f.W), int32(f.H)) {
			return false
		}
		g.contour, g.scale = c, s
	}
	hr, _, _ := syscall.SyscallN(g.draw, g.handle, uintptr(unsafe.Pointer(f)), uintptr(unsafe.Pointer(&e.layer.pix[0])))
	runtime.KeepAlive(f)
	runtime.KeepAlive(e)
	if int32(hr) < 0 {
		return false
	}
	var r win.RECT
	if !win.IsWindowVisible(e.hwnd) || !win.GetWindowRect(e.hwnd, &r) || r.Left != dst.X || r.Top != dst.Y || r.Right-r.Left != int32(f.W) || r.Bottom-r.Top != int32(f.H) {
		return win.SetWindowPos(e.hwnd, win.HWND_TOPMOST, dst.X, dst.Y, int32(f.W), int32(f.H), win.SWP_NOACTIVATE|win.SWP_SHOWWINDOW)
	}
	return true
}

type renderStats struct {
	times [120]time.Duration
	count int
	total time.Duration
}

func (s *renderStats) record(d time.Duration) {
	i := s.count % len(s.times)
	s.total += d - s.times[i]
	s.times[i] = d
	s.count++
}
func (e *edgeNotice) rendererInfo() map[string]any {
	count := min(e.stats.count, len(e.stats.times))
	return map[string]any{"gpu": e.gpu.handle != 0, "frames": count, "milliseconds": float64(e.stats.total) / float64(max(1, count)) / 1e6}
}
func (e *edgeNotice) setRenderer(enable bool) error {
	before := e.gpu.handle != 0
	if before == enable {
		return nil
	}
	if !e.switchRenderer(enable) {
		return fmt.Errorf("Direct2D / DirectComposition: %s", localText("Не удалось переключить режим графики"))
	}
	var err error
	if enable {
		err = os.Remove(softwareFlag())
		if os.IsNotExist(err) {
			err = nil
		}
	} else {
		err = os.MkdirAll(filepath.Dir(softwareFlag()), 0700)
		if err == nil {
			err = os.WriteFile(softwareFlag(), []byte("CPU"), 0600)
		}
	}
	if err != nil {
		e.switchRenderer(before)
	}
	e.tick(time.Now())
	return err
}
