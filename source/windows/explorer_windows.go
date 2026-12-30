package main

import (
	"golang.org/x/sys/windows"
	"runtime"
	"syscall"
	"unsafe"
)

// Only called from a background worker while received file cards exist.
func viewingDownloads(downloads, inbox string) bool {
	if downloads == "" || inbox == "" {
		return false
	}
	if _, err := loadRadio(); err != nil {
		return false
	}
	probe, err := windows.GetProcAddress(nativeModule, "NX_ViewingDownloads")
	if err != nil {
		return false
	}
	root, err := windows.UTF16PtrFromString(downloads)
	if err != nil {
		return false
	}
	dir, err := windows.UTF16PtrFromString(inbox)
	if err != nil {
		return false
	}
	ok, _, _ := syscall.SyscallN(probe, uintptr(unsafe.Pointer(root)), uintptr(unsafe.Pointer(dir)))
	runtime.KeepAlive(root)
	runtime.KeepAlive(dir)
	return ok != 0
}

func openInbox(folder string) bool {
	path, err := windows.UTF16PtrFromString(folder)
	if folder == "" || err != nil {
		return false
	}
	result, _, _ := windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteW").Call(0, 0, uintptr(unsafe.Pointer(path)), 0, 0, 1)
	runtime.KeepAlive(path)
	return int64(result) > 32
}
