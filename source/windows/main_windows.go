package main

import (
	"encoding/json"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"
)

func protect(b []byte, save bool) []byte {
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	var err error
	if save {
		err = windows.CryptProtectData(&in, nil, nil, 0, nil, 1, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, nil, 0, nil, 1, &out)
	}
	if err != nil {
		panic(err)
	}
	defer windows.LocalFree(windows.Handle(uintptr(unsafe.Pointer(out.Data))))
	return append([]byte(nil), unsafe.Slice(out.Data, out.Size)...)
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "--dashboard" {
		runDashboard()
		return
	}
	uiEnglish = loadLanguage()
	if len(os.Args) > 1 && os.Args[1] == "--apply-update" {
		applyStaged()
		return
	}
	if len(os.Args) > 1 {
		if os.Args[1] == tabOrigin {
			tabNative()
			return
		}
		if os.Args[1] == "--radio-check" {
			// Validate DLL loading and ABI only: do not activate any Bluetooth
			// or Wi-Fi device, modify settings, or start the application.
			_, err := loadRadio()
			message := localText("Nexora.Radio.dll — загружена; ABI 1.\nПроверка радиомодулей и соединения ещё не выполнялась.")
			flags := uint32(64)
			if err != nil {
				message = err.Error()
				flags = 16
			}
			title, _ := windows.UTF16PtrFromString("Nexora 1.4.0 — WinRT")
			body, _ := windows.UTF16PtrFromString(message)
			windows.MessageBox(0, body, title, flags)
			if err != nil {
				os.Exit(1)
			}
			return
		}
		if os.Args[1] == "--install-tabs" {
			exe, err := os.Executable()
			if err != nil {
				os.Exit(1)
			}
			if !strings.EqualFold(exe, installedPath()) {
				if exec.Command(installedPath(), "--install-tabs").Run() != nil {
					os.Exit(1)
				}
				return
			}
			if installTabs() != nil {
				os.Exit(1)
			}
			return
		}
	}
	runtime.LockOSThread()
	// COM may try to launch a process for an old toast after Nexora exited.
	// Never reopen a stale session or start a second Bluetooth listener for that.
	for _, arg := range os.Args[1:] {
		if arg == "--toast-activate" || arg == "-Embedding" || arg == "/Embedding" {
			return
		}
	}
	defer func() {
		if failure := recover(); failure != nil {
			msg, _ := windows.UTF16PtrFromString(fmt.Sprint(localText("Ошибка запуска Nexora — "), failure))
			windows.MessageBox(0, msg, nil, 16)
		}
	}()
	lock, ok := beginApp()
	if !ok {
		return
	}
	defer windows.CloseHandle(lock)
	var l windows.Handle

	var e error
	path := filepath.Join(os.Getenv("LOCALAPPDATA"), "PhoneBridge", "bluetooth.bin")
	if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		panic(e)
	}
	s := &Server{remoteUpdates: make(chan struct{}, 1)}
	s.remoteSystem = s.platformRemote
	if b, e := os.ReadFile(filepath.Join(filepath.Dir(path), "lan-phone.txt")); e == nil {
		s.setLANHint(string(b))
	}
	s.pc, _ = os.Hostname()
	s.save = func(id Identity) bool {
		b, _ := json.Marshal(id)
		if e := os.WriteFile(path+".tmp", protect(b, true), 0600); e != nil {
			return false
		}
		if e := os.Rename(path+".tmp", path); e != nil {
			return false
		}
		return true
	}
	reset := func() {
		s.stopLAN()
		s.setLANHint("")
		_ = os.Remove(filepath.Join(filepath.Dir(path), "lan-phone.txt"))
		id := generate()
		if !s.replacePairing(id) {
			panic(localText("Не удалось записать ключ"))
		}
	}
	if b, e := os.ReadFile(path); os.IsNotExist(e) {
		reset()
	} else {
		var id Identity
		if json.Unmarshal(protect(b, false), &id) != nil || len(id.Token) != 43 {
			panic("identity")
		}
		s.set(id)
	}
	defer s.stopLAN()
	if !s.identity.LAN {
		l = tryBT()
	}
	runUI(s, reset, l)
}

func tryBT() (h windows.Handle) {
	defer func() {
		if recover() != nil {
			h = 0
		}
	}()
	return startBT()
}
