package main

import (
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"unsafe"
)

// Run on an interactive Windows desktop with hardware D3D11 and the matching DLL.
func TestPanelDevice(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(filepath.Dir(exe), radioBinary)); err != nil {
		t.Skip("place DLL next to test executable")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	class, _ := windows.UTF16PtrFromString("STATIC")
	h := win.CreateWindowEx(0x00200000|win.WS_EX_TOOLWINDOW, class, nil, win.WS_POPUP, 0, 0, 496, 184, 0, 0, win.GetModuleHandle(nil), nil)
	if h == 0 {
		t.Fatal("hidden test HWND")
	}
	defer win.DestroyWindow(h)
	var g panelGPU
	if !g.open(h) {
		t.Fatal("GPU initialization")
	}
	defer g.close()
	a := applyPreset(defaultPanelAppearance(), "Smoke")
	for _, s := range []float64{1, 1, 1.25, 1.5, 1} {
		c := a.flowContour(416, 164, .8)
		f := makeGPUFrame(int(496*s), int(184*s), s, c, a.Background, a, 1, 1)
		pixels := make([]uint32, int(f.W*f.H))
		hr, _, _ := syscall.SyscallN(g.draw, g.handle, uintptr(unsafe.Pointer(&f)), uintptr(unsafe.Pointer(&pixels[0])))
		runtime.KeepAlive(pixels)
		runtime.KeepAlive(&f)
		if int32(hr) < 0 {
			t.Fatalf("draw scale %.2f HRESULT %#x", s, uint32(hr))
		}
	}
}
