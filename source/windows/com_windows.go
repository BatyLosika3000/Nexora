package main

// Minimal COM helpers shared by the existing OLE drag-and-drop target.
// These helpers do not register an activator or create registry entries.
import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func comGUID(s string) windows.GUID {
	g, e := windows.GUIDFromString(s)
	if e != nil {
		panic(e)
	}
	return g
}
func hresult(name string, r uintptr) error {
	if int32(r) < 0 {
		return fmt.Errorf("%s (0x%08X)", name, uint32(r))
	}
	return nil
}

type desktopCOM struct{ vtable *[32]uintptr }

//go:uintptrescapes
func comMethod(obj *desktopCOM, index int, a ...uintptr) uintptr {
	params := append([]uintptr{uintptr(unsafe.Pointer(obj))}, a...)
	r, _, _ := syscall.SyscallN(obj.vtable[index], params...)
	runtime.KeepAlive(obj)
	return r
}
