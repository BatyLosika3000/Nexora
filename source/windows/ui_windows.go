package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"github.com/lxn/win"
	qr "github.com/skip2/go-qrcode"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os"
	"path/filepath"

	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unsafe"
)

func startup(enable *bool) (bool, error) {
	const key = `Software\Microsoft\Windows\CurrentVersion\Run`
	k, _, err := registry.CreateKey(registry.CURRENT_USER, key, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer k.Close()
	marker := filepath.Join(os.Getenv("LOCALAPPDATA"), "PhoneBridge", "screen.txt.startup-off")
	exe := installedPath()
	value := startupCommand(exe)
	current, _, err := k.GetStringValue("PhoneBridge")
	if err != nil && err != registry.ErrNotExist {
		return false, err
	}
	if enable != nil && !*enable {
		if err = k.DeleteValue("PhoneBridge"); err != nil && err != registry.ErrNotExist {
			return strings.EqualFold(value, current), err
		}
		return false, os.WriteFile(marker, []byte("off"), 0600)
	}
	disabled := fileExists(marker)
	if enable == nil && disabled {
		return false, nil
	}
	if enable != nil || migrateStartup(current, disabled, exe) {
		if !fileExists(exe) {
			return false, fmt.Errorf("%s", localText("Установи Nexora из архива"))
		}
		if err = k.SetStringValue("PhoneBridge", value); err != nil {
			return false, err
		}
		if enable != nil {
			if err = os.Remove(marker); err != nil && !os.IsNotExist(err) {
				return true, err
			}
		}
		current, _, err = k.GetStringValue("PhoneBridge")
		if err != nil {
			return false, err
		}
	}
	return strings.EqualFold(value, current), nil
}
func row(items ...Widget) Composite {
	return Composite{Layout: HBox{MarginsZero: true, Spacing: 8}, Children: items}
}
func displayQR(m *walk.MainWindow, s *Server, network bool) {
	s.mu.Lock()
	key := s.identity.Token
	bound := s.identity.Install != ""
	s.mu.Unlock()
	if bound {
		walk.MsgBox(m, "Nexora", localText("Телефон уже привязан. Для замены сбрось связь на обоих устройствах."), walk.MsgBoxIconInformation)
		return
	}
	code := "PBB2|" + key
	title := localText("Сопряжение Bluetooth")
	instructions := localText("Сопряги устройства по Bluetooth. В Nexora на телефоне выбери этот ПК и отсканируй код.")
	if network {
		ips := strings.Split(addressesLAN(), ",")
		if len(ips) == 0 || ips[0] == "" {
			walk.MsgBox(m, "Nexora", localText("Нет локального IPv4. Подключи ПК к роутеру."), walk.MsgBoxIconInformation)
			return
		}
		code = "PBL1|" + ips[0] + "|" + key
		title = localText("Сопряжение по локальной сети")
		instructions = localText("Подключи телефон по Wi-Fi к тому же роутеру, что и ПК. Отсканируй QR. Если автообнаружение не сработает, введи IP телефона в настройках Nexora.")
	}
	if err := s.selectLAN(network); err != nil {
		walk.MsgBox(m, "Nexora", localText("Не удалось запустить локальное подключение: ")+err.Error(), walk.MsgBoxIconError)
		return
	}
	q, e := qr.New(code, qr.Medium)
	if e != nil {
		return
	}
	bmp, e := walk.NewBitmapFromImage(q.Image(300))
	if e != nil {
		return
	}
	defer bmp.Dispose()
	var dlg *walk.Dialog
	form := (Dialog{AssignTo: &dlg, Title: title, FixedSize: true, Background: SolidColorBrush{Color: mdColor(mdSurface)}, Layout: VBox{}, Children: []Widget{
		TextLabel{MinSize: Size{Width: 300}, TextColor: mdColor(mdText), Text: instructions, MaxSize: Size{Width: 320}},
		ImageView{Image: bmp, Mode: ImageViewModeIdeal, MinSize: Size{Width: 300, Height: 300}},
		Label{TextColor: mdColor(mdMuted), Text: localText("Код содержит ключ. Не пересылай его.")},
		PushButton{Visible: !network, Text: localText("Сопрячь устройства в Windows"), OnClicked: func() { launch("ms-settings:bluetooth") }},
		PushButton{Text: localText("Закрыть"), OnClicked: func() { dlg.Accept() }},
	}})
	if form.Create(m) == nil {
		mdStyleMain(dlg)
		dlg.Run()
	}
}
func runUI(s *Server, reset func(), bt windows.Handle) {
	startInTray := len(os.Args) > 1 && os.Args[1] == "--tray"
	startupChecked, startupErr := startup(nil)
	tabsError := installTabs()
	var listening atomic.Bool
	appearance = loadDesktopAppearance()
	setDesktopPalette(appearance)
	var m *walk.MainWindow
	var shuttingDown atomic.Bool
	syncUI := func(f func()) {
		if shuttingDown.Load() {
			return
		}
		m.Synchronize(func() {
			if !shuttingDown.Load() {
				f()
			}
		})
	}
	tabs := new(bridgePages)
	var quick *walk.Action

	var memory *walk.Label
	var status, statusDot, feedback, video, toastMode, received, nearStatus, wakeStatus, prewarmStatus *walk.Label
	var bleScanner scannerState
	var history *walk.TextEdit
	var targets *walk.ComboBox
	var draft *walk.LineEdit
	var hide, autostart, indicatorEnabled, prewarmEnabled *walk.CheckBox
	var send *walk.PushButton
	var linkBox, lanIPBox *walk.LineEdit
	var zone *dropZone
	var busy bool
	var phoneLink string
	var clipboardStatus *walk.Label
	var uploadStatus *walk.Label
	var cancelReceiveButton *walk.PushButton
	var sendClipboardButton *walk.PushButton
	downloads, _ := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0)
	if downloads == "" {
		if home, e := os.UserHomeDir(); e == nil {
			downloads = filepath.Join(home, "Downloads")
		}
	}
	uploadFolder := ""
	if downloads != "" {
		uploadFolder = filepath.Join(downloads, "PhoneBridge")
	}
	s.mu.Lock()
	s.uploadRoot = uploadFolder
	s.uploadAddresses = func() (string, string) { return addresses(), wifiRoutes() }
	s.mu.Unlock()
	var tray *walk.NotifyIcon
	var notes, allNotes []Note
	var pop *notificationPopup
	var edge *edgeNotice
	var selected, pending string
	pendingPopup := map[string]bool{}
	var changing bool

	var log string
	path := filepath.Join(os.Getenv("LOCALAPPDATA"), "PhoneBridge", "screen.txt")
	refreshLog := func() {
		log = ""
		for _, v := range allNotes {
			stamp := time.UnixMilli(v.Time).Local().Format("02.01  15:04")
			log += stamp + "    " + v.App + "    " + v.Title + "\r\n" + strings.ReplaceAll(v.Body, "\n", "\r\n") + "\r\n\r\n"
			if len(log) > 46000 {
				log = strings.ToValidUTF8(log[:44000], "")
				break
			}
		}
		if log == "" {
			history.SetText(localText("Пока нет уведомлений.\r\nНовые сообщения появятся здесь."))
		} else {
			history.SetText(log)
		}
	}
	refresh := func() {
		changing = true
		var names []string
		index := -1
		for i, n := range notes {
			if n.ID == selected {
				index = i
			}
			names = append(names, strings.Join(strings.Fields(n.App+"   ·   "+n.Title+"   —   "+n.Body), " "))
		}
		if index < 0 {
			selected = ""
			draft.SetText("")
		}
		targets.SetModel(names)
		targets.SetCurrentIndex(index)
		draft.SetEnabled(index >= 0)
		send.SetEnabled(index >= 0)
		changing = false
		if pop != nil {
			pop.update(allNotes, notes, hide.Checked(), "")
		}
	}
	remove := func(id string) {
		for i, n := range notes {
			if n.ID == id {
				notes = append(notes[:i], notes[i+1:]...)
				refresh()
				break
			}
		}
	}
	clear := func() {
		log = ""
		history.SetText(localText("Пока нет уведомлений.\r\nНовые сообщения появятся здесь."))
		notes = nil
		allNotes = nil
		pendingPopup = map[string]bool{}
		selected = ""
		pending = ""
		if edge != nil {
			edge.clear()
		}
		refresh()
		feedback.SetText("")
	}
	sendReply := func(id, text string) (string, bool) {
		if id == "" {
			return localText("Выбери свежее уведомление с ответом"), false
		}
		if strings.TrimSpace(text) == "" {
			return localText("Введи текст сообщения"), false
		}
		msg, _ := json.Marshal(map[string]string{"ID": id, "Text": text})
		message, ok := s.enqueue(base64.StdEncoding.EncodeToString(msg))
		feedback.SetText(message)
		if ok {
			pending = id
			if edge != nil {
				edge.statusLine(localText("Отправляю ответ…"))
			}
		}
		remove(id)
		return message, ok
	}
	reply := func() { message, _ := sendReply(selected, draft.Text()); feedback.SetText(message) }
	var cancelBatch context.CancelFunc
	var stopButton *walk.PushButton
	stopBatch := func() {
		if cancelBatch != nil {
			cancelBatch()
			stopButton.SetEnabled(false)
		}
	}
	startBatch := func(items []string, probe bool, result ...chan bool) {
		if busy {
			if len(result) > 0 {
				result[0] <- false
			}
			return
		}
		busy = true
		allowBT := !probe
		largeBT := false
		ctx, cancel := context.WithCancel(context.Background())
		cancelBatch = cancel
		stopButton.SetEnabled(true)
		if zone != nil {
			zone.begin(items[0], 1, len(items))
		}
		report := func(msg string) {
			syncUI(func() {
				video.SetText(msg)
				if zone != nil {
					zone.report(msg)
				}
			})
		}
		go func() {
			var err error
			if probe {
				var dir string
				dir, err = os.MkdirTemp("", "pb-wifi-")
				if err == nil {
					defer os.RemoveAll(dir)
					items[0] = filepath.Join(dir, items[0])
					err = os.WriteFile(items[0], make([]byte, 2<<20), 0600)
				}
				if err != nil {
					items = nil
				}
			}
			for index, item := range items {
				if ctx.Err() != nil {
					err = ctx.Err()
					break
				}
				if index > 0 && zone != nil {
					syncUI(func() { zone.begin(item, index+1, len(items)) })
				}
				if link := droppedLink(item); link != "" {
					report(localText("Передаю ссылку по Bluetooth…"))
					err = s.sendLink(ctx, link)
				} else {
					report(localText("Подготовка…"))
					err = func() error {
						path, cleanup, err := prepareTransferPath(ctx, item, report)
						if err != nil {
							return err
						}
						defer cleanup()
						if path != item && zone != nil {
							syncUI(func() {
								caption := filepath.Base(path)
								if len(items) > 1 {
									caption = fmt.Sprintf(localText("%d из %d  ·  %s"), index+1, len(items), caption)
								}
								zone.caption = caption
								zone.dirty = true
							})
						}
						return s.sendRoutedFile(ctx, path, addresses(), wifiRoutes(), allowBT, largeBT, report)
					}()
				}
				if err != nil {
					break
				}
			}
			syncUI(func() {
				cancelled := ctx.Err() != nil && err != nil
				if len(result) > 0 {
					result[0] <- err == nil && !cancelled
				}
				cancel()
				cancelBatch = nil
				stopButton.SetEnabled(false)
				busy = false
				msg := localText("Получено телефоном")
				if err != nil {
					msg = err.Error()
					if cancelled {
						msg = localText("Передача отменена")
					}
				}
				video.SetText(msg)
				if zone != nil {
					zone.complete(msg, err != nil, cancelled)
				}
				if probe && !cancelled {

					walk.MsgBox(m, localText("Проверка Wi-Fi"), msg+"\r\n\r\n"+s.diagnostics(), walk.MsgBoxIconInformation)
				}
			})
		}()
	}
	sendText := func(v string) {
		if busy {
			return
		}
		if !validClipboard(v) {
			clipboardStatus.SetText(localText("Нужен обычный текст до 4096 байт"))
			if zone != nil {
				zone.complete(localText("Некорректный или слишком длинный текст"), true, false)
			}
			return
		}
		busy = true
		sendClipboardButton.SetEnabled(false)
		ctx, cancel := context.WithCancel(context.Background())
		cancelBatch = cancel
		stopButton.SetEnabled(true)
		clipboardStatus.SetText(localText("Передаю текст по Bluetooth…"))
		video.SetText(localText("Передаю текст по Bluetooth…"))
		if zone != nil {
			zone.beginText()
		}
		go func() {
			err := s.sendClipboard(ctx, v)
			syncUI(func() {
				cancelled := ctx.Err() != nil && err != nil
				cancel()
				cancelBatch = nil
				busy = false
				sendClipboardButton.SetEnabled(true)
				stopButton.SetEnabled(false)
				msg := localText("Текст передан телефону")
				if err != nil {
					msg = err.Error()
					if cancelled {
						msg = localText("Передача отменена")
					}
				}
				clipboardStatus.SetText(msg)
				video.SetText(msg)
				if zone != nil {
					zone.complete(msg, err != nil, cancelled)
				}
			})
		}()
	}
	sendClip := func() {
		if busy {
			return
		}
		v, e := walk.Clipboard().Text()
		if e != nil || !validClipboard(v) {
			clipboardStatus.SetText(localText("Выбери текст в Win+V (до 4096 байт)"))
			return
		}
		sendText(v)
	}
	submit := func(items []string) { startBatch(items, false) }
	title := Font{Family: "Segoe UI Semibold", PointSize: 12}
	blue := mdColor(mdPrimary)
	ink := mdColor(mdText)
	muted := mdColor(mdMuted)
	paper := SolidColorBrush{Color: mdColor(mdSurface)}
	lavender := SolidColorBrush{Color: mdColor(mdBase)}
	field := SolidColorBrush{Color: mdColor(mdField)}
	page := VBox{Margins: Margins{Left: 24, Right: 24, Top: 20, Bottom: 20}, Spacing: 11}
	card := func(children ...Widget) Composite {
		return Composite{Name: "md-card", Background: SolidColorBrush{Color: mdColor(mdRaised)}, Layout: VBox{Margins: Margins{Left: 16, Right: 16, Top: 12, Bottom: 12}, Spacing: 7}, Children: children}
	}
	heading := func(t string) Label {
		return Label{Text: t, Font: Font{Family: "Segoe UI", PointSize: 20, Bold: true}, TextColor: ink}
	}
	e := (MainWindow{AssignTo: &m, Visible: false, Title: "Nexora", Background: lavender, Font: Font{Family: "Segoe UI", PointSize: 10}, Size: Size{Width: 1000, Height: 760}, MinSize: Size{Width: 900, Height: 690}, Layout: VBox{Margins: Margins{Left: 20, Right: 20, Top: 14, Bottom: 18}, Spacing: 14}, Children: []Widget{
		row(Label{Text: "\ue8ce", Font: Font{Family: "Segoe MDL2 Assets", PointSize: 19}, TextColor: blue}, Label{Text: "Nexora", Font: Font{Family: "Segoe UI", PointSize: 19, Bold: true}, TextColor: ink}, HSpacer{},
			Composite{Name: "md-status", Background: SolidColorBrush{Color: mdColor(mdRaised)}, Layout: HBox{Margins: Margins{Left: 12, Right: 12, Top: 7, Bottom: 7}, Spacing: 7}, Children: []Widget{
				Label{AssignTo: &statusDot, Text: "●", TextColor: blue}, Label{EllipsisMode: EllipsisEnd, AssignTo: &status, TextColor: muted, Text: localText("Ожидание телефона")}}},
			PushButton{Name: "outlined", MinSize: Size{Width: 94, Height: 36}, Text: localText("В трей"), OnClicked: func() { m.Hide() }}),
		Composite{Layout: HBox{MarginsZero: true, Spacing: 16}, StretchFactor: 1, Children: []Widget{
			Composite{Background: lavender, MinSize: Size{Width: 202}, MaxSize: Size{Width: 202}, Layout: VBox{MarginsZero: true, Spacing: 8}, Children: []Widget{
				tabs.nav(0, "\ue715", localText("Уведомления")), tabs.nav(1, "\ue898", localText("Передача")), tabs.nav(2, "\ue713", localText("Настройки")), VSpacer{},
				Label{Text: localText("  Версия 1.1.24"), TextColor: muted}}},
			Composite{Name: "md-page", AssignTo: &tabs.pages[0], Background: paper, StretchFactor: 1, Layout: page, Children: []Widget{
				row(heading(localText("Уведомления")), HSpacer{}, PushButton{Name: "outlined", MinSize: Size{Height: 36, Width: 98}, Text: localText("Очистить"), OnClicked: clear}),
				Composite{Name: "md-field", Background: field, StretchFactor: 3, MinSize: Size{Height: 160}, Layout: VBox{Margins: Margins{Left: 5, Right: 5, Top: 5, Bottom: 5}, Spacing: 0}, Children: []Widget{
					TextEdit{AssignTo: &history, Background: field, ReadOnly: true, VScroll: true, Text: localText("Пока нет уведомлений.\r\nНовые сообщения появятся здесь."), MaxLength: 60000, MinSize: Size{Height: 125}, StretchFactor: 1}}},
				Label{Text: localText("Быстрый ответ"), Font: title, TextColor: blue},
				ComboBox{AssignTo: &targets, Background: field, MinSize: Size{Height: 36}, Model: []string{}},
				row(Composite{Name: "md-field", Background: field, StretchFactor: 5, Layout: VBox{Margins: Margins{Left: 4, Right: 4, Top: 6, Bottom: 6}, Spacing: 0}, Children: []Widget{LineEdit{AssignTo: &draft, Background: field, MaxLength: 1000, Enabled: false, CueBanner: localText("Выбери сообщение выше")}}}, PushButton{Name: "primary", MinSize: Size{Height: 36, Width: 105}, AssignTo: &send, Enabled: false, Text: localText("Ответить"), OnClicked: reply}),
				Label{EllipsisMode: EllipsisEnd, AssignTo: &feedback, Text: localText("Ответ через действие исходного уведомления"), TextColor: muted},
			}},
			Composite{Name: "md-page", AssignTo: &tabs.pages[1], Visible: false, Background: paper, StretchFactor: 1, Layout: page, Children: []Widget{
				heading(localText("Передача")), card(Label{Text: localText("На телефон"), Font: title, TextColor: blue},
					TextLabel{MinSize: Size{Width: 180}, TextColor: muted, Text: localText("Перетащи файл, папку, ссылку, вкладку или выделенный текст к верхнему центру экрана. Папки отправляются как ZIP.")},
					row(PushButton{MinSize: Size{Height: 33}, Text: localText("Показать полоску"), OnClicked: func() {
						if zone != nil {
							if !zone.busy {
								zone.reset()
							}
							zone.show()
						}
					}}, HSpacer{})),
				row(Composite{Name: "md-field", Background: field, StretchFactor: 5, Layout: VBox{Margins: Margins{Left: 4, Right: 4, Top: 6, Bottom: 6}, Spacing: 0}, Children: []Widget{LineEdit{AssignTo: &linkBox, Background: field, CueBanner: "https://…"}}}, PushButton{Name: "primary", MinSize: Size{Height: 36}, Text: localText("Отправить ссылку"), OnClicked: func() {
					if v := strings.TrimSpace(linkBox.Text()); validLink(v) {
						submit([]string{v})
					} else {
						video.SetText(localText("Введи ссылку HTTP или HTTPS"))
					}
				}}),
				PushButton{Name: "primary", MinSize: Size{Height: 38}, Text: localText("Отправить файл…"), OnClicked: func() {
					d := walk.FileDialog{Title: localText("Отправить файл на телефон"), Filter: localText("Все файлы (*.*)|*.*")}
					if ok, _ := d.ShowOpen(m); ok {
						submit([]string{d.FilePath})
					}
				}},
				row(PushButton{MinSize: Size{Height: 33}, AssignTo: &sendClipboardButton, Text: localText("Отправить буфер обмена"), OnClicked: sendClip}, Label{EllipsisMode: EllipsisEnd, AssignTo: &clipboardStatus, Text: localText("Win+V · текст"), TextColor: blue}, HSpacer{}),
				row(Label{EllipsisMode: EllipsisEnd, AssignTo: &video, TextColor: blue, Text: localText("Ожидаю передачу")}, HSpacer{}, PushButton{Name: "danger", MinSize: Size{Height: 34}, AssignTo: &stopButton, Enabled: false, Text: localText("Отменить передачу"), OnClicked: stopBatch}),
				row(PushButton{MinSize: Size{Height: 33}, Text: localText("Проверить Wi-Fi · 2 МБ"), OnClicked: func() {
					if !busy {
						startBatch([]string{"Nexora-WiFi-Test.bin"}, true)
					}
				}}, PushButton{MinSize: Size{Height: 33}, Text: "Wi-Fi Direct", OnClicked: func() {
					b, ok := s.radioInfo()
					msg := directReason(b, ok)
					if msg == "" {
						msg = localText("Телефон готов. Для проверки в разных сетях используй «Проверить Wi-Fi · 2 МБ». Android может запросить подтверждение.")
					}
					if ok {
						s.mu.Lock()
						age := time.Since(s.radio.last)
						s.mu.Unlock()
						msg += fmt.Sprintf(localText("\r\n%s · статус %.1f с назад"), directUplinkStatus(b), age.Seconds())
					}
					if ok && b.NativeCapable {
						msg += localText("\r\nЭкспериментальный P2P доступен.")
					}
					if ok && b.PhoneVPN {
						msg += localText("\r\nVPN активен. Для передачи по Wi-Fi нужен доступ к локальной сети на обоих устройствах.")
					}
					walk.MsgBox(m, "Wi-Fi Direct", msg, walk.MsgBoxIconInformation)
				}}, PushButton{MinSize: Size{Height: 33}, Text: localText("Диагностика"), OnClicked: func() {
					walk.MsgBox(m, localText("Последняя передача"), s.diagnostics(), walk.MsgBoxIconInformation)
				}}, HSpacer{}),
				card(Label{Text: localText("С телефона"), Font: title, TextColor: blue},
					Label{EllipsisMode: EllipsisEnd, AssignTo: &received, TextColor: muted, Text: localText("Пока нет полученных ссылок")},
					Label{EllipsisMode: EllipsisEnd, AssignTo: &uploadStatus, TextColor: muted, Text: localText("Полученные файлы · Загрузки / PhoneBridge")},
					row(PushButton{MinSize: Size{Height: 33}, Text: localText("Папка файлов"), OnClicked: func() {
						if uploadFolder != "" && os.MkdirAll(uploadFolder, 0700) == nil {
							launch(uploadFolder)
						}
					}},
						PushButton{MinSize: Size{Height: 33}, Text: localText("Открыть ссылку"), OnClicked: func() {
							if validLink(phoneLink) {
								launch(phoneLink)
							}
						}}, PushButton{Name: "danger", MinSize: Size{Height: 34}, AssignTo: &cancelReceiveButton, Text: localText("Отменить приём"), Enabled: false, OnClicked: func() {
							s.mu.Lock()
							if s.upload != nil {
								s.abortUploadLocked(s.upload, "cancelled")
							}
							s.mu.Unlock()
						}})), VSpacer{}}}, Composite{Name: "md-page", AssignTo: &tabs.pages[2], Visible: false, Background: paper, StretchFactor: 1, Layout: page, Children: []Widget{heading(localText("Настройки")),
				card(Label{Text: localText("Связь с телефоном"), Font: title, TextColor: blue},
					TextLabel{MinSize: Size{Width: 180}, TextColor: muted, Text: localText("Для уведомлений выбери этот компьютер в Nexora на телефоне и сканируй QR.")},
					row(PushButton{Name: "primary", MinSize: Size{Height: 33}, Text: localText("Bluetooth + Wi-Fi · QR"), OnClicked: func() { displayQR(m, s, false) }}, PushButton{MinSize: Size{Height: 33}, Text: localText("Локальная сеть · QR"), OnClicked: func() { displayQR(m, s, true) }}, PushButton{Name: "danger", MinSize: Size{Height: 33}, Text: localText("Сбросить связь"), OnClicked: func() {
						if busy {
							walk.MsgBox(m, "Nexora", localText("Дождись завершения передачи"), walk.MsgBoxIconInformation)
							return
						}
						if walk.MsgBox(m, "Nexora", localText("Заменить ключ Bluetooth для всех телефонов?"), walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) == walk.DlgCmdYes {
							reset()
							clear()
						}
					}}, HSpacer{}),
					row(LineEdit{AssignTo: &lanIPBox, Text: s.lanHint, CueBanner: localText("IP телефона (если поиск не сработал)"), MaxLength: 15, StretchFactor: 1}, PushButton{Text: localText("Сохранить IP"), OnClicked: func() {
						host := strings.TrimSpace(lanIPBox.Text())
						if !s.setLANHint(host) {
							walk.MsgBox(m, "Nexora", localText("Введи локальный IPv4 телефона или оставь поле пустым."), walk.MsgBoxIconInformation)
							return
						}
						if e := os.WriteFile(filepath.Join(filepath.Dir(path), "lan-phone.txt"), []byte(host), 0600); e != nil {
							walk.MsgBox(m, "Nexora", e.Error(), walk.MsgBoxIconError)
							return
						}
						walk.MsgBox(m, "Nexora", localText("Адрес сохранён. Nexora повторит подключение."), walk.MsgBoxIconInformation)
					}}),
					Label{EllipsisMode: EllipsisEnd, AssignTo: &nearStatus, TextColor: muted, Text: localText("BLE: ожидание")},
					Label{EllipsisMode: EllipsisEnd, AssignTo: &wakeStatus, TextColor: muted, Text: localText("GATT · ожидание телефона")},
					CheckBox{MinSize: Size{Height: 34}, AssignTo: &prewarmEnabled, Text: localText("Подготавливать Wi-Fi Direct рядом"), Checked: !fileExists(path + ".direct-warm-off")},
					Label{EllipsisMode: EllipsisEnd, AssignTo: &prewarmStatus, TextColor: muted, Text: localText("Wi-Fi Direct · ожидание")}),
				row(Label{Text: "Windows", Font: title, TextColor: blue}, HSpacer{}, PushButton{MinSize: Size{Height: 33}, Text: languageLabel(), OnClicked: func() { chooseLanguage(m) }}),
				Label{EllipsisMode: EllipsisEnd, AssignTo: &memory, TextColor: muted, Text: ramMB()},
				CheckBox{MinSize: Size{Height: 34}, AssignTo: &hide, Text: localText("Скрывать текст во всплывающих уведомлениях"), Checked: !fileExists(path + ".preview")},
				Label{EllipsisMode: EllipsisEnd, AssignTo: &toastMode, TextColor: muted, Text: localText("Настраиваю верхнюю панель…")},
				PushButton{Name: "primary", MinSize: Size{Height: 36}, Text: localText("Внешний вид верхней панели"), OnClicked: func() {
					appearanceDialog(m, func(v panelAppearance, preview bool) {
						appearance = v
						if pop != nil {
							pop.applyAppearance()
						}
						var cursor win.POINT
						win.GetCursorPos(&cursor)
						if zone != nil {
							if zone.visible {
								zone.work = panelWork(cursor)
							}
							zone.dirty = true
						}
						if edge != nil {
							edge.bg, edge.ink, edge.secondary, edge.highlight = v.Background, v.Text, v.muted(), v.Accent
							if edge.active != nil {
								edge.work = panelWork(cursor)
							}
							edge.dirty = true
							now := time.Now()
							if preview && (zone == nil || !zone.busy && !zone.visible) && (pop == nil || !pop.win.Visible()) && (edge.active == nil || edge.compact && len(edge.unread) == 0 || edge.active == &edge.demo) {
								if edge.active != &edge.demo {
									edge.demo = edgeEvent{Note: Note{App: "Nexora", Title: localText("Предпросмотр"), Body: localText("Настройка внешнего вида")}, status: true}
									edge.start(&edge.demo, now)
								}
								edge.until = now.Add(24 * time.Hour)
							}
							if !preview && edge.active == &edge.demo {
								edge.retreat(now)
							}
							edge.tick(now)
						}
					})
				}},
				PushButton{MinSize: Size{Height: 33}, Text: localText("Проверить верхнюю панель"), OnClicked: func() {
					if edge != nil {
						edge.statusLine(localText("Проверка связи · локальный тест"))
					} else if pop != nil {
						pop.openHistory()
					} else {
						toastMode.SetText(localText("Верхняя панель недоступна · история в основном окне"))
					}
				}},
				CheckBox{MinSize: Size{Height: 34}, AssignTo: &autostart, Text: localText("Запускать в трее при входе в Windows"), Checked: startupChecked},
				CheckBox{MinSize: Size{Height: 34}, AssignTo: &indicatorEnabled, Text: localText("Постоянный индикатор связи в панели"), Checked: !fileExists(path + ".indicator-off")},
				TextLabel{MinSize: Size{Width: 180}, TextColor: muted, Text: localText("История хранится в памяти до выхода. Модель телефона определяется автоматически.")}, VSpacer{},
			}},
		}},
	}}).Create()
	if e != nil {
		panic(e)
	}
	defer m.Dispose()
	mdStyleMain(m)
	appIcon := walk.IconInformation()
	if ico, err := walk.NewIconFromResourceId(1); err == nil {
		appIcon = ico
		defer ico.Dispose()
		_ = m.SetIcon(ico)
	}
	updateConnection := func(online bool) {
		now := time.Now()
		reduce := zone != nil && zone.reduce
		if !panelConnection.update(indicatorEnabled.Checked(), online, now, reduce) {
			return
		}
		if zone != nil {
			zone.dirty = true
		}
		if pop != nil && pop.win.Visible() {
			pop.surface.Invalidate()
			pop.kick()
		}
		if edge != nil {
			edge.dirty = true
			edge.tick(now)
		}
	}
	indicatorEnabled.Clicked().Attach(func() {
		if indicatorEnabled.Checked() {
			os.Remove(path + ".indicator-off")
		} else {
			os.WriteFile(path+".indicator-off", []byte("off"), 0600)
		}
		_, online := s.radioInfo()
		updateConnection(online && (listening.Load() || s.lanActive()))
	})

	tabs.SetCurrentIndex(0)
	// Existing startup opt-in refreshed by startup(nil); unchecked stays unchecked.
	s.mu.Lock()
	s.proximity.enabled = true
	s.prewarmEnabled = prewarmEnabled.Checked()
	if data, err := os.ReadFile(path + ".near-rssi"); err == nil {
		if v, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil && v >= -100 && v <= -10 {
			s.proximity.threshold = v
		}
	}
	s.mu.Unlock()
	nearCtx, nearCancel := context.WithCancel(context.Background())
	wakeDone := make(chan struct{})
	go func() { defer close(wakeDone); s.wakeLoop(nearCtx) }()
	scanDone := make(chan struct{})
	go func() { defer close(scanDone); bleScanner.run(nearCtx, s) }()
	prewarmDone := make(chan struct{})
	go func() { defer close(prewarmDone); nearPublisher.loop(nearCtx, s) }()
	prewarmEnabled.Clicked().Attach(func() {
		on := prewarmEnabled.Checked()
		s.mu.Lock()
		s.prewarmEnabled = on
		s.mu.Unlock()
		if on {
			os.Remove(path + ".direct-warm-off")
		} else {
			os.WriteFile(path+".direct-warm-off", []byte("off"), 0600)
		}
	})
	defer func() {
		nearCancel()
		deadline := time.NewTimer(3 * time.Second)
		defer deadline.Stop()
		for _, done := range []chan struct{}{scanDone, wakeDone, prewarmDone} {
			select {
			case <-done:
			case <-deadline.C:
				return
			}
		}
	}()

	zone, e = newDropZone(m, submit, sendText)
	if e != nil {
		video.SetText(e.Error())
	} else {
		defer zone.close()
		defer listenTabs(m, zone, func(link string, done chan bool) { startBatch([]string{link}, false, done) })()
		zone.enabled = true
	}
	linkBox.KeyDown().Attach(func(key walk.Key) {
		if key == walk.KeyReturn {
			if v := strings.TrimSpace(linkBox.Text()); validLink(v) {
				submit([]string{v})
			} else {
				video.SetText(localText("Введи ссылку HTTP или HTTPS"))
			}
		}
	})

	if zone != nil {
		zone.cancel = stopBatch
	}
	hide.Clicked().Attach(func() {
		if hide.Checked() {
			os.Remove(path + ".preview")
		} else {
			os.WriteFile(path+".preview", []byte("show"), 0600)
		}
		if pop != nil {
			pop.update(allNotes, notes, hide.Checked(), "")
		}
		if edge != nil {
			edge.setPrivacy(hide.Checked())
		}
	})
	autostart.Clicked().Attach(func() {
		on := autostart.Checked()
		checked, err := startup(&on)
		autostart.SetChecked(checked)
		if err != nil {
			walk.MsgBox(m, localText("Автозагрузка"), err.Error(), walk.MsgBoxIconError)
		}
	})
	targets.CurrentIndexChanged().Attach(func() {
		if changing {
			return
		}
		i := targets.CurrentIndex()
		if i < 0 || i >= len(notes) {
			return
		}
		selected = notes[i].ID
		draft.SetText("")
		draft.SetEnabled(true)
		send.SetEnabled(true)
	})
	draft.KeyDown().Attach(func(key walk.Key) {
		if key == walk.KeyReturn {
			reply()
		}
	})
	// Explorer can still be initializing at sign-in.
	deadline := time.Now().Add(12 * time.Second)
	for {
		tray, e = walk.NewNotifyIcon(m)
		if e == nil {
			break
		}
		if !startInTray || time.Now().After(deadline) {
			panic(fmt.Errorf(localText("Не удалось добавить значок Nexora в трей: %w"), e))
		}
		time.Sleep(500 * time.Millisecond)
	}
	defer tray.Dispose()
	tray.SetIcon(appIcon)
	tray.SetToolTip("Nexora")
	if err := tray.SetVisible(true); err != nil {
		startInTray = false
		m.Show()
	}
	// Reconcile Walk's cached proposed size with the restored HWND in physical pixels.
	refreshLayout := func() {
		if shuttingDown.Load() || !m.Visible() || win.IsIconic(m.Handle()) {
			return
		}
		bounds := m.BoundsPixels()
		if bounds.Width <= 0 || bounds.Height <= 0 {
			return
		}
		if !win.IsZoomed(m.Handle()) {
			m.SetBoundsPixels(bounds)
		}
		client := m.ClientBoundsPixels()
		root := m.AsContainerBase()
		if root.Handle() != m.Handle() && root.BoundsPixels() != client {
			root.SetBoundsPixels(client)
		}
		m.RequestLayout()
	}
	redraw := func() {
		if m.Visible() && !win.IsIconic(m.Handle()) {
			win.RedrawWindow(m.Handle(), nil, 0, win.RDW_INVALIDATE|win.RDW_ERASE|win.RDW_ALLCHILDREN|win.RDW_UPDATENOW)
		}
	}
	restore := func() {
		if shuttingDown.Load() {
			return
		}
		m.Show()
		win.ShowWindow(m.Handle(), win.SW_RESTORE)
		win.SetForegroundWindow(m.Handle())
		refreshLayout()
		redraw()
		syncUI(redraw)
	}
	var popErr error
	pop, popErr = newNotificationPopup(m, func(id, text string) (string, bool) {
		message, ok := sendReply(id, text)
		if ok {
			pendingPopup[id] = true
		}
		return message, ok
	})
	if popErr != nil {
		toastMode.SetText(localText("Панель недоступна · ") + popErr.Error())
	} else {
		defer pop.dispose()
		pop.mediaCommand = s.enqueueMedia
		s.mediaNotify = func(v mediaSnapshot) {
			syncUI(func() {
				if pop != nil && !pop.disposed {
					pop.setMedia(v)
					if edge != nil {
						edge.setMedia(v)
					}
				}
			})
		}
		pop.clearLocal = clear
		pop.removeLocal = func(id string) {
			for i, n := range allNotes {
				if n.ID == id {
					allNotes = append(allNotes[:i], allNotes[i+1:]...)
					break
				}
			}
			for i, n := range notes {
				if n.ID == id {
					notes = append(notes[:i], notes[i+1:]...)
					break
				}
			}
			if edge != nil {
				edge.unread = readEdgeEvent(edge.unread, &edgeEvent{Note: Note{ID: id}})
				if edge.pending != nil && edge.pending.ID == id {
					edge.pending = nil
				}
				edge.dirty = true
			}
			delete(pendingPopup, id)
			refreshLog()
			refresh()
		}
		toastMode.SetText(localText("Уведомления в собственной панели"))
		pop.update(allNotes, notes, hide.Checked(), "")
		if zone != nil {
			edge, popErr = newEdgeNotice(zone, pop)
			if popErr == nil {
				defer edge.dispose()
				edge.cancelUpload = func() {
					s.mu.Lock()
					if s.upload != nil {
						s.abortUploadLocked(s.upload, "cancelled")
					}
					s.mu.Unlock()
				}
				toastMode.SetText(localText("Уведомления у верхней полоски"))
			} else {
				toastMode.SetText(localText("Верхняя панель недоступна · ") + popErr.Error())
			}
		}
	}
	if edge == nil {
		indicatorEnabled.SetEnabled(false)
	}
	_, initialOnline := s.radioInfo()
	updateConnection(initialOnline && (listening.Load() || s.lanActive()))
	tray.MessageClicked().Attach(restore)
	tray.MouseDown().Attach(func(x, y int, b walk.MouseButton) {
		if b == walk.LeftButton {
			restore()
		}
	})
	openNotes := walk.NewAction()
	openNotes.SetText(localText("Уведомления"))
	openNotes.Triggered().Attach(func() {
		if pop != nil {
			if edge != nil && edge.active != nil && !pop.win.Visible() {
				pop.work = edge.work
				ratio := edge.frameScale / (float64(max(96, int(win.GetDpiForWindow(edge.hwnd)))) / 96)
				pop.sourceW, pop.sourceH = edge.contour.w*ratio, edge.contour.h*ratio
				pop.sourceBadge = edge.compact
				pop.fromPlayer = edge.active == &edge.player && !edge.compact
				if !edge.compact {
					pop.sourceEvent = edge.active
				}
				pop.openHistory()
				edge.dismiss()
			} else {
				pop.openHistory()
			}
			win.SetForegroundWindow(pop.win.Handle())
		} else {
			tabs.SetCurrentIndex(0)
			restore()
		}
	})
	tray.ContextMenu().Actions().Add(openNotes)
	if edge != nil {
		showPlayer := walk.NewAction()
		showPlayer.SetText(localText("Показать плеер"))
		showPlayer.Triggered().Attach(func() {
			if edge.media.Session == "" {
				return
			}
			edge.showFull(time.Now())
			if pop.win.Visible() {
				pop.hideForPlayer()
			} else {
				edge.tick(time.Now())
			}
		})
		tray.ContextMenu().Actions().Add(showPlayer)
	}
	browserSetup := walk.NewAction()
	browserSetup.SetText(localText("Расширение Chrome и Edge"))
	browserSetup.Triggered().Attach(func() { showBrowserSetup(m) })
	tray.ContextMenu().Actions().Add(browserSetup)
	quick = walk.NewAction()
	quick.SetText(localText("Передача файлов и ссылок"))
	quick.Triggered().Attach(func() {
		tabs.SetCurrentIndex(1)
		restore()
	})
	tray.ContextMenu().Actions().Add(quick)
	clipAction := walk.NewAction()
	clipAction.SetText(localText("Отправить буфер на телефон"))
	clipAction.Triggered().Attach(sendClip)
	tray.ContextMenu().Actions().Add(clipAction)
	requestExit := func() {
		if shuttingDown.Load() {
			return
		}
		receiving := false
		if s.mu.TryLock() {
			receiving = s.upload != nil
			s.mu.Unlock()
		}
		if busy || receiving {
			restore()
			if walk.MsgBox(m, "Nexora", localText("Передача ещё выполняется. Отменить её и закрыть приложение?"), walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
				return
			}
		}
		if !shuttingDown.CompareAndSwap(false, true) {
			return
		}
		if cancelBatch != nil {
			cancelBatch()
		}
		nearCancel()
		if pop != nil {
			pop.closing = true
			pop.stopAnimation()
			pop.win.Hide()
			win.ShowWindow(pop.backdrop, win.SW_HIDE)
		}
		if edge != nil {
			edge.dismiss()
		}
		if zone != nil {
			zone.enabled = false
			zone.stopTimer()
			zone.noticeTick = nil
			zone.noticeReturn = nil
			win.ShowWindow(zone.win.Handle(), win.SW_HIDE)
		}
		panelConnection.update(false, false, time.Now(), true)
		tray.SetVisible(false)
		m.Hide()
		// Keep the main HWND alive until its message loop exits and deferred
		// owners release the auxiliary windows, timer and native resources.
		walk.App().Exit(0)
	}
	exit := walk.NewAction()
	exit.SetText(localText("Выйти"))
	exit.Triggered().Attach(requestExit)
	tray.ContextMenu().Actions().Add(exit)
	var redrawTimer *time.Timer
	defer func() {
		if redrawTimer != nil {
			redrawTimer.Stop()
		}
	}()
	m.SizeChanged().Attach(func() {
		if shuttingDown.Load() {
			return
		}
		if win.IsIconic(m.Handle()) {
			m.Hide()
			return
		}
		if redrawTimer != nil {
			redrawTimer.Stop()
		}
		redrawTimer = time.AfterFunc(80*time.Millisecond, func() { syncUI(func() { refreshLayout(); redraw() }) })
	})
	m.Closing().Attach(func(prevent *bool, reason walk.CloseReason) { *prevent = true; requestExit() })

	s.mu.Lock()
	s.clipboard = func(v string) {
		syncUI(func() {
			if e := walk.Clipboard().SetText(v); e != nil {
				clipboardStatus.SetText(localText("Windows не приняла текст в буфер"))
				return
			}
			clipboardStatus.SetText(localText("Текст получен · Win+V"))
			if edge != nil {
				edge.push(&edgeEvent{Note: Note{App: "Nexora", Title: localText("Буфер обмена"), Body: localText("Текст получен · Win+V")}, status: true}, hide.Checked())
			}
		})
	}
	s.uploadProgress = func(msg string, active bool) {
		syncUI(func() {
			uploadStatus.SetText(msg)
			cancelReceiveButton.SetEnabled(active)
			if edge != nil {
				edge.uploadStatus(msg, active)
			}
		})
	}
	s.uploadNotice = func(name, path, batch string) {
		syncUI(func() {
			uploadStatus.SetText(localText("Получено: ") + name)
			id := "received-" + batch
			if batch == "" {
				id = "received-" + path
			}
			// While the user has not dismissed the received-files card,
			// further completed files share it even across separate sends.
			if edge != nil {
				for _, item := range edge.unread {
					if item.FileCount > 0 {
						id = item.ID
						break
					}
				}
			}
			n := receivedFileNote(allNotes, id, name, time.Now().UnixMilli())
			allNotes = mergeNotification(allNotes, n)
			action := func() { launch(uploadFolder) }
			if pop != nil {
				pop.update(allNotes, notes, hide.Checked(), n.ID)
				pop.setAction(n.ID, action)
			}
			if edge != nil {
				edge.push(&edgeEvent{Note: n, persistent: true, action: action}, hide.Checked())
			}
		})
	}
	s.mu.Unlock()
	s.share = func(link string) {
		syncUI(func() {
			phoneLink = link
			received.SetText(link)
			n := Note{ID: fmt.Sprintf("link-%d", time.Now().UnixNano()), App: "Nexora", Title: localText("Получена ссылка"), Body: link, Time: time.Now().UnixMilli()}
			allNotes = mergeNotification(allNotes, n)
			action := func() {
				if validLink(link) {
					launch(link)
				}
			}
			if pop != nil {
				pop.update(allNotes, notes, hide.Checked(), n.ID)
				pop.setAction(n.ID, action)
			}
			if edge != nil {
				edge.push(&edgeEvent{Note: n, persistent: true, action: action}, hide.Checked())
			}
		})
	}
	var last string
	s.send = func(n Note) {
		syncUI(func() {
			last = time.Now().Format("15:04:05")
			allNotes = mergeNotification(allNotes, n)
			refreshLog()
			if n.Source != "" {
				filtered := notes[:0]
				for _, old := range notes {
					if old.Source != n.Source {
						filtered = append(filtered, old)
					} else if selected == old.ID {
						selected = ""
					}
				}
				notes = filtered
			}
			if n.Reply {
				notes = append([]Note{n}, notes...)
				if selected == "" {
					selected = n.ID
				}
			}
			refresh()
			if pop != nil {
				pop.update(allNotes, notes, hide.Checked(), n.ID)
				if !pop.win.Visible() {
					if edge != nil {
						edge.preview(n, hide.Checked())
					} else {
						pop.openNote(n.ID)
					}
				}
			} else {
				// The history is still available via the main window and tray menu.
				feedback.SetText(localText("Новое уведомление · история в основном окне"))
			}
		})
	}
	s.notify = func(u update) {
		syncUI(func() {
			if edge != nil && u.ID != "" && (pendingPopup[u.ID] || u.ID == pending) {
				edge.statusLine(u.Status)
			}
			remove(u.ID)
			if pendingPopup[u.ID] {
				delete(pendingPopup, u.ID)
				if pop != nil {
					pop.setReplyStatus(u.ID, u.Status)
				}
			}
			if u.ID == pending && pending != "" {
				feedback.SetText(u.Status)
				pending = ""
			} else if u.ID == "" {
				feedback.SetText(u.Status)
			}
		})
	}
	// Start the LAN client only after all application callbacks are installed.
	s.mu.Lock()
	useLAN := s.identity.LAN
	s.mu.Unlock()
	if useLAN {
		_ = s.startLAN()
	}
	go func(h windows.Handle) {
		for !shuttingDown.Load() {
			if h != 0 {
				listening.Store(true)
				s.serve(h)
				listening.Store(false)
				windows.Closesocket(h)
				windows.WSACleanup()
			}
			time.Sleep(2 * time.Second)
			if s.lanActive() {
				h = 0
				continue
			}
			h = tryBT()
		}
	}(bt)
	go func() {
		for range time.Tick(3 * time.Second) {
			if shuttingDown.Load() {
				return
			}
			s.mu.Lock()
			s.expire()
			s.checkIdleLocked(time.Now())
			idle := s.idleDirect != nil
			linked := s.wakeReady && s.radio.info.WakeLinked
			wakeText := s.wakeStage
			p := s.proximity
			now := time.Now()
			proximityText := "BLE: " + bleScanner.label()
			if !p.enabled {
				proximityText = localText("BLE: выключен")
			} else if p.fresh(now) {
				threshold := p.enterThreshold()
				position := p.position(now)
				proximityText = fmt.Sprintf(localText("BLE: %.0f дБм · %s (порог %d)"), p.filtered, position, threshold)
			}
			s.mu.Unlock()
			b, ok := s.radioInfo()
			if p.enabled && ok && p.fresh(now) && b.ProximityStatus == "active UUID low" {
				proximityText += localText(" · экономичный BLE")
			}
			if p.enabled && ok && !p.fresh(now) {
				if !b.Proximity {
					proximityText = localText("BLE: включи определение близости на телефоне")
				} else if b.ProximityStatus != "" {
					proximityText += localText(" · телефон: ") + b.ProximityStatus
				}
			}
			switch {
			case !ok:
				wakeText = localText("ожидание связи с телефоном")
			case linked:
				wakeText = localText("подключён")
			case b.WakeTicket == "":
				wakeText = localText("телефон не сообщил о готовности GATT · проверь APK 0.10.6")
			case !p.fresh(now):
				wakeText = localText("ожидание маяка")
			case p.address == 0:
				wakeText = localText("нет адреса BLE")
			case wakeText == "":
				wakeText = localText("ожидание подключения")
			}
			syncUI(func() {
				if p.enabled {
					if p.nearby(now) && nearPublisher.label() == "" && !idle {
						if why := directReason(b, ok); why != "" {
							proximityText += " · " + why
						}
					}
				}
				if s.lanActive() {
					nearStatus.SetText(localText("Локальная сеть · Wi-Fi / Ethernet"))
					prewarmStatus.SetText(localText("Wi-Fi Direct не используется"))
					wakeStatus.SetText(localText("Bluetooth не используется"))
					prewarmEnabled.SetEnabled(false)
				} else {
					nearStatus.SetText(proximityText)
					prewarmStatus.SetText("Wi-Fi Direct · " + nearPublisher.label())
					wakeStatus.SetText("GATT · " + wakeText)
					prewarmEnabled.SetEnabled(true)
				}
				if memory != nil && m.Visible() {
					memory.SetText(ramMB())
				}
				updateConnection((listening.Load() || s.lanActive()) && ok)
				if pop != nil {
					v := s.mediaInfo()
					pop.setMedia(v)
					if edge != nil {
						edge.setMedia(v)
					}
				}
				if !listening.Load() && !s.lanActive() {
					statusDot.SetTextColor(mdColor(mdError))
					status.SetText(localText("Жду включения Bluetooth…"))
					return
				}
				model := s.owner()
				if model == "" {
					model = "Bluetooth"
					if s.lanActive() {
						model = localText("Локальная сеть")
					}
				}
				text := model + localText("   ·   Ожидание телефона")
				if last != "" {
					text = model + localText("   ·   Получено в ") + last
				}
				if ok {
					statusDot.SetTextColor(mdColor(mdSuccess))
					text = model + localText("   ·   На связи")
				}
				if !ok {
					statusDot.SetTextColor(mdColor(mdPrimary))
				}
				if idle && ok {
					text += localText("   ·   Wi-Fi Direct готов")
				}
				if status.Text() != text {
					status.SetText(text)
				}
			})
		}
	}()
	if startInTray {
		m.Hide()
	} else {
		m.Show()
		refreshLayout()
		syncUI(redraw)
		s.mu.Lock()
		unbound := s.identity.Install == ""
		s.mu.Unlock()
		if startupErr != nil {
			walk.MsgBox(m, localText("Автозагрузка"), startupErr.Error(), walk.MsgBoxIconError)
		}
		if tabsError != nil {
			walk.MsgBox(m, localText("Расширение браузера"), tabsError.Error(), walk.MsgBoxIconError)
		}
		if unbound {
			m.Show()
			displayQR(m, s, bt == 0 || s.lanActive())
		}
		if len(os.Args) > 1 && os.Args[1] == "--installed" && tabsError == nil {
			if walk.MsgBox(m, localText("Расширение браузера"), localText("Настроить расширение Chrome или Edge сейчас?"), walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) == walk.DlgCmdYes {
				showBrowserSetup(m)
			}
		}
	}
	m.Run()
	shuttingDown.Store(true)
	nearCancel()
	if s.mu.TryLock() {
		if s.upload != nil {
			s.abortUploadLocked(s.upload, "cancelled")
		}
		s.mu.Unlock()
	}
}

func fileExists(path string) bool { _, err := os.Stat(path); return err == nil }

var processMemory = windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")

func ramMB() string {
	var counters struct {
		Size, Faults                                                                             uint32
		Peak, Working, PeakPaged, Paged, PeakNonPaged, NonPaged, Pagefile, PeakPagefile, Private uintptr
	}
	counters.Size = uint32(unsafe.Sizeof(counters))
	result, _, _ := processMemory.Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&counters)), uintptr(counters.Size))
	if result == 0 {
		return localText("Память недоступна")
	}
	return fmt.Sprintf(localText("Nexora.exe    •    Рабочий набор %.1f МБ    •    Приватная память %.1f МБ"), float64(counters.Working)/1048576, float64(counters.Private)/1048576)
}
