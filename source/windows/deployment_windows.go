package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func appDir() string        { return filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "PhoneBridge") }
func installedPath() string { return filepath.Join(appDir(), appBinary) }
func dialog(text string, kind uint32) int32 {
	title, _ := windows.UTF16PtrFromString("Nexora 1.1.24")
	msg, _ := windows.UTF16PtrFromString(text)
	r, _ := windows.MessageBox(0, msg, title, kind)
	return r
}

// Normal UI launch and installation share a lock. Native messaging and
// diagnostics are independent short-lived processes and never acquire it.
func beginApp() (windows.Handle, bool) {
	src, err := os.Executable()
	if err != nil || !filepath.IsAbs(os.Getenv("LOCALAPPDATA")) {
		dialog(localText("Не удалось определить путь установки."), 16)
		return 0, false
	}
	tray := len(os.Args) > 1 && os.Args[1] == "--tray"
	// The compatibility executable is kept at the old installed path only.
	// Forward old shortcuts to the current Nexora executable.
	if strings.EqualFold(src, filepath.Join(appDir(), legacyAppBinary)) {
		cmd := exec.Command(installedPath(), os.Args[1:]...)
		cmd.Dir = appDir()
		if err := cmd.Start(); err != nil {
			if !tray {
				dialog(localText("Не удалось запустить Nexora. Повтори установку.\n")+err.Error(), 16)
			}
		} else {
			cmd.Process.Release()
		}
		return 0, false
	}
	name, _ := windows.UTF16PtrFromString(`Local\PhoneBridge.Desktop.UI`)
	lock, err := windows.CreateMutex(nil, false, name)
	if err != nil {
		if lock != 0 {
			windows.CloseHandle(lock)
		}
		if !tray {
			if err == windows.ERROR_ALREADY_EXISTS {
				dialog(localText("Nexora уже запущен. Для обновления выбери «Выйти» в трее и повтори запуск."), 64)
			} else {
				dialog(err.Error(), 16)
			}
		}
		return 0, false
	}
	if strings.EqualFold(src, installedPath()) {
		return lock, true
	}
	defer func() {
		if lock != 0 {
			windows.CloseHandle(lock)
		}
	}()
	if tray {
		// A stale Run entry pointing into an old download must never launch
		// an old UI or overwrite the installed browser bundle.
		cmd := exec.Command(installedPath(), "--tray")
		cmd.Dir = appDir()
		windows.CloseHandle(lock)
		lock = 0
		if cmd.Start() == nil {
			cmd.Process.Release()
		}
		return 0, false
	}
	fresh := !fileExists(installedPath()) && !fileExists(filepath.Join(appDir(), legacyAppBinary))

	if dialog(localText("Установить или обновить Nexora для текущего пользователя?\n\n")+appDir()+localText("\n\nЗакрой прошлую версию через трей. Настройки и сопряжение сохранятся. Программа зарегистрирует связь с расширением Chrome и Edge. Ранее включённый автозапуск будет перенесён."), 0x24) != 6 {
		return 0, false
	}
	if err = installRelease(src, appDir(), radioDLLSHA256); err != nil {
		dialog(fmt.Sprintf(localText("Обновление не завершено. Закрой Nexora через трей и повтори установку.\n%v"), err), 16)
		return 0, false
	}
	windows.CloseHandle(lock)
	lock = 0
	flag := "--updated"
	if fresh {
		flag = "--installed"
	}
	cmd := exec.Command(installedPath(), flag)
	cmd.Dir = appDir()
	if err = cmd.Start(); err != nil {
		dialog(localText("Не удалось запустить установленную версию.\n")+err.Error(), 16)
	} else {
		cmd.Process.Release()
	}
	return 0, false
}
