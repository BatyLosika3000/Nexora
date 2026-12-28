package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"golang.org/x/sys/windows/registry"
)

type browserTarget struct{ name, exe, folder, page string }

var supportedBrowsers = []browserTarget{
	{"Google Chrome", "chrome.exe", filepath.Join("Google", "Chrome", "Application"), "chrome://extensions/"},
	{"Microsoft Edge", "msedge.exe", filepath.Join("Microsoft", "Edge", "Application"), "edge://extensions/"},
}

func browserExecutable(b browserTarget) string {
	valid := func(path string) bool {
		if !filepath.IsAbs(path) || !strings.EqualFold(filepath.Base(path), b.exe) {
			return false
		}
		info, err := os.Stat(path)
		return err == nil && info.Mode().IsRegular()
	}
	for _, hive := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
			k, err := registry.OpenKey(hive, filepath.FromSlash("Software/Microsoft/Windows/CurrentVersion/App Paths/"+b.exe), registry.QUERY_VALUE|view)
			if err != nil {
				continue
			}
			path, _, err := k.GetStringValue("")
			k.Close()
			path = strings.Trim(path, "\"")
			if err == nil && valid(path) {
				return path
			}
		}
	}
	for _, root := range []string{os.Getenv("LOCALAPPDATA"), os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramW6432")} {
		if !filepath.IsAbs(root) {
			continue
		}
		path := filepath.Join(root, b.folder, b.exe)
		if valid(path) {
			return path
		}
	}
	return ""
}

func showBrowserSetup(owner *walk.MainWindow) {
	if err := installTabs(); err != nil {
		walk.MsgBox(owner, localText("Расширение браузера"), err.Error(), walk.MsgBoxIconError)
		return
	}
	dir := filepath.Join(appDir(), extensionDir)
	var dlg *walk.Dialog
	var state *walk.Label
	copyPath := func() bool {
		if err := walk.Clipboard().SetText(dir); err != nil {
			state.SetText(localText("Не удалось скопировать путь. Выдели его вручную."))
			return false
		}
		state.SetText(localText("Путь скопирован. Вставь его в окно выбора папки."))
		return true
	}
	openBrowser := func(b browserTarget) {
		path := browserExecutable(b)
		if path == "" {
			state.SetText(fmt.Sprintf(localText("%s не найден. Открой вручную: %s"), b.name, b.page))
			return
		}
		if !copyPath() {
			return
		}
		// Start only the fixed browser's settings page, with no security flags,
		// automation, profile edits, extension installation policy or elevation.
		cmd := exec.Command(path, b.page)
		cmd.Dir = filepath.Dir(path)
		if err := cmd.Start(); err != nil {
			state.SetText(fmt.Sprintf(localText("Не удалось открыть %s. Открой вручную: %s"), b.name, b.page))
			return
		}
		cmd.Process.Release()
	}
	form := Dialog{AssignTo: &dlg, Title: localText("Расширение браузера"), FixedSize: true, Background: SolidColorBrush{Color: mdColor(mdSurface)}, Layout: VBox{}, MinSize: Size{Width: 490}, Children: []Widget{
		TextLabel{Text: localText("Расширение подготовлено. Связь с Nexora зарегистрирована."), TextColor: mdColor(mdText)},
		TextLabel{Text: localText("Открой свой браузер. Включи режим разработчика, нажми «Загрузить распакованное расширение» и вставь скопированный путь (Ctrl+V)."), MaxSize: Size{Width: 460}, TextColor: mdColor(mdText)},
		Composite{Layout: HBox{}, Children: []Widget{
			PushButton{Text: localText("Chrome · открыть и скопировать путь"), OnClicked: func() { openBrowser(supportedBrowsers[0]) }},
			PushButton{Text: localText("Edge · открыть и скопировать путь"), OnClicked: func() { openBrowser(supportedBrowsers[1]) }},
		}},
		LineEdit{Text: dir, ReadOnly: true},
		Composite{Layout: HBox{}, Children: []Widget{
			PushButton{Text: localText("Копировать путь"), OnClicked: func() { copyPath() }},
			PushButton{Text: localText("Открыть папку"), OnClicked: func() { launch(dir) }},
		}},
		TextLabel{Text: localText("Если расширение уже загружено из этой папки, достаточно нажать «Обновить» (Reload). При старом пути удали старую копию и загрузи эту папку один раз."), MaxSize: Size{Width: 460}, TextColor: mdColor(mdMuted)},
		Label{AssignTo: &state, Text: localText("Путь не зависит от версии Nexora."), TextColor: mdColor(mdPrimary)},
		PushButton{Text: localText("Готово"), OnClicked: func() { dlg.Accept() }},
	}}
	if err := form.Create(owner); err != nil {
		walk.MsgBox(owner, localText("Расширение браузера"), err.Error(), walk.MsgBoxIconError)
		return
	}
	mdStyleMain(dlg)
	dlg.Run()
}
