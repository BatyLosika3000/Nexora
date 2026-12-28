package main

import (
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"os"
	"path/filepath"
	"strings"
)

func languagePath() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "PhoneBridge", "language.txt")
}
func loadLanguage() bool {
	b, _ := os.ReadFile(languagePath())
	return strings.TrimSpace(string(b)) == "en"
}
func languageLabel() string {
	if loadLanguage() {
		return "Language · English"
	}
	return "Язык · Русский"
}
func chooseLanguage(owner *walk.MainWindow) {
	var dlg *walk.Dialog
	var selection *walk.ComboBox
	current := 0
	if loadLanguage() {
		current = 1
	}
	var choice int
	form := Dialog{AssignTo: &dlg, Title: "Language / Язык", FixedSize: true, Layout: VBox{}, Children: []Widget{
		ComboBox{AssignTo: &selection, MinSize: Size{Width: 260, Height: 36}, Model: []string{"Русский", "English"}, CurrentIndex: current},
		TextLabel{MinSize: Size{Width: 260}, Text: "Restart Nexora after changing the language.\r\nПерезапустите Nexora после смены языка."},
		Composite{Layout: HBox{}, Children: []Widget{
			PushButton{Text: "Cancel / Отмена", OnClicked: func() { dlg.Cancel() }},
			PushButton{Text: "Save / Сохранить", OnClicked: func() { choice = selection.CurrentIndex(); dlg.Accept() }},
		}},
	}}
	if form.Create(owner) != nil {
		return
	}
	mdStyleMain(dlg)
	if dlg.Run() != walk.DlgCmdOK {
		return
	}
	code := "ru"
	if choice == 1 {
		code = "en"
	}
	if err := os.MkdirAll(filepath.Dir(languagePath()), 0700); err != nil {
		walk.MsgBox(owner, "Nexora", err.Error(), walk.MsgBoxIconError)
		return
	}
	if err := replaceFile(languagePath(), []byte(code)); err != nil {
		walk.MsgBox(owner, "Nexora", err.Error(), walk.MsgBoxIconError)
		return
	}
	if (choice == 1) != uiEnglish {
		walk.MsgBox(owner, "Nexora", "Exit Nexora from the tray and start it again.\r\nВыйдите из Nexora через трей и запустите снова.", walk.MsgBoxIconInformation)
	}
}
