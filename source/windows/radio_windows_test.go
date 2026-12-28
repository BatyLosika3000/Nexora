package main

import (
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Build this test binary next to Nexora.Radio.dll on Windows and run it
// without touching Bluetooth/Wi-Fi. Hardware integration is a separate test.
func TestNativeRadioABI(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(filepath.Dir(exe), "Nexora.Radio.dll")); err != nil {
		t.Skip("place Nexora.Radio.dll next to the test executable")
	}
	api, err := loadRadio()
	if err != nil {
		t.Fatal(err)
	}
	empty, _ := windows.UTF16PtrFromString("")
	var code uint32
	handle, _, _ := syscall.SyscallN(api.open, 0, uintptr(unsafe.Pointer(empty)), uintptr(unsafe.Pointer(empty)), uintptr(unsafe.Pointer(&code)))
	runtime.KeepAlive(empty)
	runtime.KeepAlive(&code)
	if handle != 0 {
		syscall.SyscallN(api.close, handle)
		t.Fatal("invalid mode accepted")
	}
	if code != 87 {
		t.Fatalf("expected ERROR_INVALID_PARAMETER, got %d", code)
	}
	if _, err := openRadio(radioPublisher, "", "bad"); err == nil {
		t.Fatal("invalid publisher credentials accepted")
	}
}
