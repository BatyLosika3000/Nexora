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
	"os/exec"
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

	var quick *walk.Action
	var dashboardNotice string
	savedLanguage := "ru"
	if uiEnglish {
		savedLanguage = "en"
	}

	nearStatus, wakeStatus, prewarmStatus := localText("BLE: ожидание"), localText("GATT · ожидание телефона"), localText("Wi-Fi Direct · ожидание")
	var status, statusDot, feedback, video, toastMode, received *walk.Label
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
	remoteAction := walk.NewAction()
	defer s.stopRemote()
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
			stopButton.SetVisible(false)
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
		stopButton.SetVisible(true)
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
				stopButton.SetVisible(false)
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

					dashboardNotice = msg
				}
			})
		}()
	}
	sendClipData := func(v string, photo []byte) {
		if busy {
			return
		}
		if photo == nil && !validClipboard(v) {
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
		stopButton.SetVisible(true)
		clipboardStatus.SetText(localText("Передаю содержимое буфера…"))
		video.SetText(localText("Передаю содержимое буфера…"))
		if zone != nil {
			zone.beginText()
		}
		go func() {
			var err error
			if photo != nil {
				err = s.sendPhoto(ctx, photo)
			} else {
				err = s.sendClipboard(ctx, v)
			}
			syncUI(func() {
				cancelled := ctx.Err() != nil && err != nil
				cancel()
				cancelBatch = nil
				busy = false
				sendClipboardButton.SetEnabled(true)
				stopButton.SetVisible(false)
				msg := localText("Буфер передан телефону")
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
	sendText := func(v string) { sendClipData(v, nil) }
	sendClip := func() {
		if busy {
			return
		}
		if data := readPhoto(uintptr(m.Handle())); data != nil {
			if len(data) == 0 {
				clipboardStatus.SetText("Ошибка чтения фото или больше 16 Мп")
				return
			}
			sendClipData("", data)
			return
		}
		v, e := walk.Clipboard().Text()
		if e != nil || !validClipboard(v) {
			clipboardStatus.SetText(localText("Скопируй текст или изображение (до 16 Мп)"))
			return
		}
		sendText(v)
	}
	applyFiles := func(old, next Note) {
		idx := currentFileIndex(allNotes, old)
		if idx < 0 || old == next {
			return
		}
		if next.received == nil {
			allNotes = append(allNotes[:idx], allNotes[idx+1:]...)
			delete(pendingPopup, old.ID)
		} else {
			allNotes[idx] = next
		}
		refreshLog()
		if pop != nil {
			pop.update(allNotes, notes, hide.Checked(), "")
		}
		if edge != nil {
			if edge.pending != nil && edge.pending.ID == old.ID {
				if next.received == nil {
					edge.pending = nil
				} else {
					edge.pending.Note = next
				}
			}
			if edge.active != nil && edge.active.ID == old.ID {
				if next.received == nil {
					edge.active.action = nil
					edge.activation = nil
					edge.retreat(time.Now())
				} else {
					edge.active.Note = next
				}
				edge.dirty = true
			}
		}
	}

	markReceivedRead := func(cards []Note) {
		for _, n := range cards {
			applyFiles(n, Note{})
		}
	}
	openReceived := func() {
		if uploadFolder != "" && os.MkdirAll(uploadFolder, 0700) == nil && openInbox(uploadFolder) {
			markReceivedRead(receivedSnapshot(allNotes))
		} else {
			dashboardNotice = localText("Не удалось открыть папку загрузок.")
		}
	}
	// Keep Shell COM calls off the UI thread. Recheck snapshot identities on return.
	watching := false
	var watchFolder func()
	watchFolder = func() {
		if watching || shuttingDown.Load() {
			return
		}
		cards := receivedSnapshot(allNotes)
		if len(cards) == 0 {
			return
		}
		watching = true
		time.AfterFunc(650*time.Millisecond, func() {
			if shuttingDown.Load() {
				return
			}
			seen := viewingDownloads(downloads, uploadFolder)
			syncUI(func() {
				watching = false
				if seen {
					markReceivedRead(cards)
				}
				watchFolder()
			})
		})
	}
	submit := func(items []string) { startBatch(items, false) }
	pairReset := func() {
		if busy {
			walk.MsgBox(m, "Nexora", localText("Дождись завершения передачи"), walk.MsgBoxIconInformation)
			return
		}
		if walk.MsgBox(m, "Nexora", localText("Заменить ключ Bluetooth для всех телефонов?"), walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) == walk.DlgCmdYes {
			reset()
			clear()
		}
	}
	saveIPValue := func() error {
		host := strings.TrimSpace(lanIPBox.Text())
		if !s.setLANHint(host) {
			return fmt.Errorf("%s", localText("Введи локальный IPv4 телефона или оставь поле пустым."))
		}
		if e := os.WriteFile(filepath.Join(filepath.Dir(path), "lan-phone.txt"), []byte(host), 0600); e != nil {
			return e
		}
		return nil
	}
	saveIP := func() {
		if err := saveIPValue(); err != nil {
			dashboardNotice = err.Error()
		} else {
			dashboardNotice = localText("Адрес сохранён. Nexora повторит подключение.")
		}
	}
	sampleMode := 1
	previewPaused := false
	applyAppearance := func(v panelAppearance, preview bool) {
		appearance = v
		if pop != nil && (!preview || pop.win.Visible()) {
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
			if preview && !previewPaused {
				edge.previewMode = sampleMode + 1
				edge.work = panelWork(cursor)
			} else {
				edge.previewMode = 0
				edge.previewShape = islandMotion{}
			}
			edge.tick(now)
		}
	}
	appearanceSettings := func() { appearanceDialog(m, applyAppearance) }
	testOverlay := func() {
		if edge != nil {
			edge.statusLine(localText("Проверка связи · локальный тест"))
		} else if pop != nil {
			pop.openHistory()
		} else {
			toastMode.SetText(localText("Верхняя панель недоступна · история в основном окне"))
		}
	}
	testNetwork := func() {
		if !busy {
			startBatch([]string{"Nexora-WiFi-Test.bin"}, true)
		}
	}
	directDiagnostic := func() string {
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
		return msg
	}
	testDirect := func() { walk.MsgBox(m, "Wi-Fi Direct", directDiagnostic(), walk.MsgBoxIconInformation) }
	sendURL := func() {
		if v := strings.TrimSpace(linkBox.Text()); validLink(v) {
			submit([]string{v})
		} else {
			video.SetText(localText("Введи ссылку HTTP или HTTPS"))
		}
	}
	pickFile := func() {
		d := walk.FileDialog{Title: localText("Отправить файл на телефон"), Filter: localText("Все файлы (*.*)|*.*")}
		if ok, _ := d.ShowOpen(m); ok {
			submit([]string{d.FilePath})
		}
	}
	openLink := func() {
		if validLink(phoneLink) {
			launch(phoneLink)
		}
	}
	cancelUpload := func() {
		s.mu.Lock()
		if s.upload != nil {
			s.abortUploadLocked(s.upload, "cancelled")
		}
		s.mu.Unlock()
	}
	showZone := func() {
		if zone != nil {
			if !zone.busy {
				zone.reset()
			}
			zone.show()
		}
	}
	title := Font{Family: "Segoe UI Semibold", PointSize: 12}
	ink, blue, muted := mdColor(mdText), mdColor(mdPrimary), mdColor(mdMuted)
	base := SolidColorBrush{Color: mdColor(mdBase)}
	paper := SolidColorBrush{Color: mdColor(mdSurface)}
	field := SolidColorBrush{Color: mdColor(mdField)}
	section := func(name string) Widget {
		icons := map[string]string{"На телефон": "\ue898", "С телефона": "\ue896", "Уведомления": "\uea8f", "Быстрый ответ": "\ue97a", "Подключение": "\ue701", "Браузер": "\ue774", "Верхняя панель": "\ue7f4", "Приложение": "\ue713", "Состояние соединения": "\ue9d9"}
		return row(Label{Text: icons[name], TextColor: blue, Font: Font{Family: "Segoe MDL2 Assets", PointSize: 12}}, Label{Text: localText(name), Font: title, TextColor: ink}, HSpacer{})
	}
	hint := func(t string) TextLabel {
		return TextLabel{Text: localText(t), MinSize: Size{Width: 160}, TextColor: muted}
	}
	action := func(label, role string, width int, f func()) PushButton {
		return PushButton{Name: role, Text: localText(label), MinSize: Size{Width: width, Height: 36}, OnClicked: f}
	}
	info := func(dst **walk.Label, t string) Label {
		return Label{AssignTo: dst, EllipsisMode: EllipsisEnd, TextColor: muted, Text: localText(t)}
	}
	input := func(edit LineEdit) Composite {
		edit.Background = field
		return Composite{Name: "md-field", Background: field, StretchFactor: 3, Layout: VBox{Margins: Margins{Left: 7, Right: 7, Top: 8, Bottom: 8}, Spacing: 0}, Children: []Widget{edit}}
	}
	card := func(children ...Widget) Composite {
		return Composite{Name: "md-page", Background: paper, Layout: VBox{Margins: Margins{Left: 20, Right: 20, Top: 17, Bottom: 17}, Spacing: 10}, Children: children}
	}
	column := func(children ...Widget) Composite {
		return Composite{MinSize: Size{Width: 404}, StretchFactor: 1, Layout: VBox{Alignment: AlignHNearVNear, MarginsZero: true, Spacing: 14}, Children: children}
	}
	var home, preferences *walk.Composite
	var switchView *walk.PushButton
	settingsOpen := false
	redraw := func() {
		if shuttingDown.Load() || !m.Visible() || win.IsIconic(m.Handle()) {
			return
		}
		win.RedrawWindow(m.Handle(), nil, 0, win.RDW_INVALIDATE|win.RDW_ERASE|win.RDW_FRAME|win.RDW_ALLCHILDREN|win.RDW_UPDATENOW)
	}

	showSettings := func(show bool) {
		if settingsOpen == show {
			return
		}
		settingsOpen = show
		// Keep the header and client enabled during page changes. Hide the
		// previous sibling first so it cannot clip the incoming child windows.
		old, next := home, preferences
		if !show {
			old, next = preferences, home
		}
		old.SetVisible(false)
		next.SetVisible(true)
		if show {
			switchView.SetText(localText("На главную"))
		} else {
			switchView.SetText(localText("Настройки"))
		}
		m.RequestLayout()
		redraw()
		// Walk may apply a pending layout after the click handler returns.
		syncUI(redraw)
	}
	diagnostics := func() {
		var dlg *walk.Dialog
		form := Dialog{AssignTo: &dlg, Title: localText("Диагностика"), Background: base, Font: Font{Family: "Segoe UI", PointSize: 10}, MinSize: Size{Width: 510}, Layout: VBox{Margins: Margins{Left: 16, Right: 16, Top: 16, Bottom: 16}, Spacing: 12}, Children: []Widget{
			card(section("Состояние соединения"), hint(nearStatus), hint(wakeStatus), hint(prewarmStatus), hint(ramMB())),
			row(action("Проверить Wi-Fi · 2 МБ", "primary", 198, func() { dlg.Accept(); testNetwork() }), action("Wi-Fi Direct", "outlined", 110, func() { dlg.Accept(); testDirect() }), action("Последняя передача", "outlined", 162, func() {
				walk.MsgBox(dlg, localText("Последняя передача"), s.diagnostics(), walk.MsgBoxIconInformation)
			})),
		}}
		if err := form.Create(m); err != nil {
			walk.MsgBox(m, "Nexora", err.Error(), walk.MsgBoxIconError)
			return
		}
		mdStyleMain(dlg)
		dlg.Run()
	}
	sendFile := action("Выбрать файл…", "primary", 148, pickFile)
	clip := action("Из буфера", "outlined", 118, sendClip)
	clip.AssignTo = &sendClipboardButton
	stop := action("Отменить", "danger", 105, stopBatch)
	stop.AssignTo = &stopButton
	stop.Visible = false
	cancelFile := action("Отменить", "danger", 105, cancelUpload)
	cancelFile.AssignTo = &cancelReceiveButton
	cancelFile.Visible = false
	replyButton := action("Ответить", "primary", 104, reply)
	replyButton.AssignTo = &send
	replyButton.Enabled = false
	var linkAction *walk.PushButton
	link := action("Открыть ссылку", "outlined", 140, openLink)
	link.AssignTo = &linkAction
	link.Enabled = false
	statusText := info(&status, "Ожидание телефона")
	statusText.MinSize = Size{Width: 230}
	statusText.StretchFactor = 1
	inbox := card(
		row(section("Уведомления"), action("Очистить", "outlined", 105, clear)),
		Composite{Name: "md-field", Background: field, StretchFactor: 3, MinSize: Size{Height: 125}, Layout: VBox{Margins: Margins{Left: 6, Right: 6, Top: 6, Bottom: 6}, Spacing: 0}, Children: []Widget{
			TextEdit{AssignTo: &history, Background: field, ReadOnly: true, VScroll: true, Text: localText("Пока нет уведомлений.\r\nНовые сообщения появятся здесь."), MaxLength: 60000, MinSize: Size{Height: 105}, StretchFactor: 1}}},
		section("Быстрый ответ"),
		ComboBox{AssignTo: &targets, Background: field, MinSize: Size{Height: 36}, Model: []string{}},
		row(input(LineEdit{AssignTo: &draft, MaxLength: 1000, Enabled: false, CueBanner: localText("Текст ответа")}), replyButton),
		info(&feedback, "Выбери уведомление для ответа"))
	inbox.StretchFactor = 1
	e := (MainWindow{AssignTo: &m, Visible: false, Title: "Nexora", Background: base, Font: Font{Family: "Segoe UI", PointSize: 10}, Size: Size{Width: 960, Height: 660}, MinSize: Size{Width: 890, Height: 595}, Layout: VBox{Margins: Margins{Left: 20, Right: 20, Top: 15, Bottom: 18}, Spacing: 15}, Children: []Widget{
		row(Label{Text: "\ue8ce", Font: Font{Family: "Segoe MDL2 Assets", PointSize: 18}, TextColor: blue}, Label{Text: "Nexora", Font: Font{Family: "Segoe UI", PointSize: 19, Bold: true}, TextColor: ink},
			Composite{Name: "md-status", Background: paper, StretchFactor: 1, Layout: HBox{Margins: Margins{Left: 14, Right: 14, Top: 8, Bottom: 8}, Spacing: 8}, Children: []Widget{Label{AssignTo: &statusDot, Text: "●", TextColor: blue}, statusText}},
			PushButton{AssignTo: &switchView, Name: "outlined", MinSize: Size{Width: 128, Height: 38}, MaxSize: Size{Width: 138, Height: 38}, Text: localText("Настройки"), OnClicked: func() { showSettings(!settingsOpen) }}),
		Composite{AssignTo: &home, StretchFactor: 1, Layout: HBox{MarginsZero: true, Spacing: 16}, Children: []Widget{
			column(
				card(section("На телефон"), hint("Перетащи файл или вкладку к верхнему краю экрана либо выбери файл здесь."),
					row(sendFile, clip),
					row(input(LineEdit{AssignTo: &linkBox, CueBanner: "https://…", OnKeyDown: func(k walk.Key) {
						if k == walk.KeyReturn {
							sendURL()
						}
					}}), action("Отправить", "outlined", 108, sendURL)),
					row(info(&video, "Ожидаю передачу"), stop), info(&clipboardStatus, "Из буфера отправляется только текст")),
				card(section("С телефона"), row(info(&uploadStatus, "Загрузки / PhoneBridge"), cancelFile), info(&received, "Пока нет полученных ссылок"),
					row(action("Открыть папку", "primary", 140, openReceived), link)), VSpacer{}),
			column(inbox),
		}},
		Composite{AssignTo: &preferences, Visible: false, StretchFactor: 1, Layout: HBox{MarginsZero: true, Spacing: 16}, Children: []Widget{
			column(
				card(section("Подключение"), hint("Выбери способ связи и отсканируй QR-код в Nexora на телефоне."),
					row(action("Локальная сеть · QR", "primary", 158, func() { displayQR(m, s, true) }), action("Bluetooth + Wi-Fi · QR", "outlined", 182, func() { displayQR(m, s, false) })),
					Label{Text: localText("IP телефона"), TextColor: ink},
					hint("Оставь поле пустым для автоматического поиска."),
					row(input(LineEdit{AssignTo: &lanIPBox, Text: s.lanHint, MaxLength: 15, CueBanner: "192.168.1.10", OnKeyDown: func(k walk.Key) {
						if k == walk.KeyReturn {
							saveIP()
						}
					}}), action("Сохранить", "outlined", 114, saveIP)),
					CheckBox{Alignment: AlignHNearVCenter, MinSize: Size{Width: 310, Height: 34}, AssignTo: &prewarmEnabled, Text: localText("Готовить Wi-Fi Direct заранее"), Checked: !fileExists(path + ".direct-warm-off")},
					row(action("Диагностика", "outlined", 126, diagnostics), action("Сбросить связь", "danger", 144, pairReset))),
				card(section("Браузер"), action("Расширение Chrome и Edge", "outlined", 245, func() { showBrowserSetup(m) })), VSpacer{}),
			column(
				card(section("Верхняя панель"),
					row(action("Внешний вид", "primary", 136, appearanceSettings), action("Проверить", "outlined", 112, testOverlay)),
					CheckBox{Alignment: AlignHNearVCenter, MinSize: Size{Width: 305, Height: 34}, AssignTo: &indicatorEnabled, Text: localText("Показывать индикатор связи"), Checked: !fileExists(path + ".indicator-off")},
					CheckBox{Alignment: AlignHNearVCenter, MinSize: Size{Width: 305, Height: 34}, AssignTo: &hide, Text: localText("Скрывать текст уведомлений"), Checked: !fileExists(path + ".preview")},
					info(&toastMode, "Настраиваю верхнюю панель…"), action("Показать область передачи", "outlined", 235, showZone)),
				card(section("Приложение"),
					CheckBox{Alignment: AlignHNearVCenter, MinSize: Size{Width: 310, Height: 34}, AssignTo: &autostart, Text: localText("Автозапуск в трее"), Checked: startupChecked},
					row(action(languageLabel(), "outlined", 165, func() { chooseLanguage(m) }), HSpacer{}, Label{Text: "1.4.0", TextColor: muted})), VSpacer{}),
		}},
	}}).Create()
	if e != nil {
		panic(e)
	}
	defer m.Dispose()
	mdStyleMain(m)
	m.VisibleChanged().Attach(func() {
		if m.Visible() {
			m.Hide()
		}
	})
	// Repaint after Walk applies the final bounds of a newly shown page.
	for _, page := range []*walk.Composite{home, preferences} {
		page.BoundsChanged().Attach(func() { syncUI(redraw) })
	}
	appIcon := walk.IconInformation()
	if ico, err := walk.NewIconFromResourceId(1); err == nil {
		appIcon = ico
		defer ico.Dispose()
		_ = m.SetIcon(ico)
	}
	updateConnection := func(online bool) {
		now := time.Now()
		reduce := zone != nil && zone.reduce
		s.mu.Lock()
		phone := snapshotPhone(s.radio.info, online && s.radio.fresh(now), s.wakeReady && s.radio.info.bleData)
		s.mu.Unlock()
		changed := dockPhone != phone && appearance.PhoneItems != ""
		dockPhone = phone
		if !panelConnection.update(indicatorEnabled.Checked(), online, now, reduce) && !changed {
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
	applyIndicator := func() {
		if indicatorEnabled.Checked() {
			os.Remove(path + ".indicator-off")
		} else {
			os.WriteFile(path+".indicator-off", []byte("off"), 0600)
		}
		_, online := s.radioInfo()
		updateConnection(online && (listening.Load() || s.lanActive()))
	}
	indicatorEnabled.Clicked().Attach(applyIndicator)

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
	applyPrewarm := func() {
		on := prewarmEnabled.Checked()
		s.mu.Lock()
		s.prewarmEnabled = on
		s.ring()
		s.mu.Unlock()
		if on {
			os.Remove(path + ".direct-warm-off")
			os.WriteFile(path+".direct-warm-on", []byte("on"), 0600)
		} else {
			os.Remove(path + ".direct-warm-on")
			os.WriteFile(path+".direct-warm-off", []byte("off"), 0600)
		}
	}
	prewarmEnabled.Clicked().Attach(applyPrewarm)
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
		defer listenTabs(s, m, zone, func(link string, done chan bool) { startBatch([]string{link}, false, done) })()
		zone.enabled = true
	}
	if zone != nil {
		zone.cancel = stopBatch
	}
	applyHide := func() {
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
	}
	hide.Clicked().Attach(applyHide)
	applyStartup := func() {
		on := autostart.Checked()
		checked, err := startup(&on)
		autostart.SetChecked(checked)
		if err != nil {
			dashboardNotice = err.Error()
		}
	}
	autostart.Clicked().Attach(applyStartup)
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
	remoteCtx, remoteEnd := context.WithCancel(context.Background())
	pcRemote := &remotePanel{s: s, m: m, tray: tray, action: remoteAction, syncUI: syncUI, ctx: remoteCtx, end: remoteEnd}
	defer pcRemote.close()
	tray.SetIcon(appIcon)
	tray.SetToolTip("Nexora")
	if err := tray.SetVisible(true); err != nil {
		startInTray = false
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
	var host dashboardHost
	var editor panelEditSession
	var recent []string
	var receivingNow bool
	var requestExit func(bool)
	optout := filepath.Join(appDir(), "manual-updates")
	updates := updateStatus{Auto: !fileExists(optout)}
	updateBlocked := func() bool {
		if busy || receivingNow || editor.active || shuttingDown.Load() || !s.mu.TryLock() {
			return true
		}
		defer s.mu.Unlock()
		return s.upload != nil
	}
	record := func(name string) {
		recent = append([]string{time.Now().Format("15:04") + "   " + name}, recent...)
		recent = recent[:min(len(recent), 100)]
	}
	endPreview := func() {
		if v, ok := editor.finish(false, appearance); ok {
			applyAppearance(v, false)
		}
	}
	dispatch := func(req dashboardRequest) dashboardResponse {
		a := [3]string{req.Action, req.Value, req.ID}
		r := dashboardResponse{Seq: req.Seq}
		fail := func(err error) {
			if err != nil {
				r.Error = err.Error()
			}
		}
		notice := func(s string) { r.Result = s }
		panelResult := func(v panelAppearance, mode int) map[string]any {
			return map[string]any{"config": v, "image": dashboardPanelImage(v, mode)}
		}
		switch a[0] {
		case "remote_prepare":
			result, err := pcRemote.prepare(a[1])
			fail(err)
			r.Result = result
		case "remote_toggle":
			r.Result = pcRemote.request(a[1], a[2])

		case "file":
			if !busy && filepath.IsAbs(a[1]) {
				if f, err := os.Stat(a[1]); err == nil && f.Mode().IsRegular() {
					submit([]string{a[1]})
				} else {
					r.Error = localText("Не удалось открыть файл")
				}
			}
		case "clip":
			if !busy {
				sendClip()
			}
		case "url":
			if !busy && len(a[1]) <= 4096 {
				linkBox.SetText(a[1])
				sendURL()
			}
		case "cancel":
			stopBatch()
		case "abort":
			cancelUpload()
		case "folder":
			openReceived()
		case "link":
			openLink()
		case "clear":
			clear()
		case "reply":
			for _, n := range notes {
				if n.ID == a[2] && len([]rune(a[1])) <= 1000 {
					msg, _ := sendReply(n.ID, a[1])
					feedback.SetText(msg)
					break
				}
			}
		case "ip":
			if len(a[1]) <= 15 {
				old := lanIPBox.Text()
				lanIPBox.SetText(strings.TrimSpace(a[1]))
				if err := saveIPValue(); err != nil {
					lanIPBox.SetText(old)
					s.setLANHint(old)
					fail(err)
				} else {
					notice(localText("Адрес сохранён. Nexora повторит подключение."))
				}
			}
		case "lan", "bt":
			v, err := dashboardQR(s, a[0] == "lan")
			fail(err)
			if err == nil {
				r.Result = v
			}
		case "bluetooth_settings":
			launch("ms-settings:bluetooth")
		case "reset":
			if busy || receivingNow {
				r.Error = localText("Дождись завершения передачи")
				break
			}
			reset()
			clear()
			lanIPBox.SetText("")
			notice(localText("Связь сброшена. Подключи телефон снова."))
		case "diag":
			r.Result = map[string]any{"lines": []string{nearStatus, wakeStatus, prewarmStatus, ramMB()}, "trace": s.diagnostics(), "direct": directDiagnostic()}
		case "test_network":
			testNetwork()
		case "renderer_info", "renderer_set":
			if edge == nil {
				r.Error = localText("Верхняя панель недоступна")
				break
			}
			if a[0] == "renderer_set" && (a[1] == "gpu" || a[1] == "cpu") {
				fail(edge.setRenderer(a[1] == "gpu"))
			}
			r.Result = edge.rendererInfo()
		case "update_releases":
			if !launch(releasePage) {
				r.Error = localText("Не удалось открыть файл")
			}
		case "update_check":
			updates.check(syncUI)
		case "update_auto":
			if updates.Auto {
				fail(os.WriteFile(optout, []byte("manual"), 0600))
			} else {
				fail(os.Remove(optout))
			}
			updates.Auto = !fileExists(optout)
			if updates.Auto {
				updates.check(syncUI)
			}
		case "update_install":
			updates.install(a[1], syncUI, updateBlocked, func() { requestExit(true) })
		case "panel_visibility":
			if editor.active {
				previewPaused = a[1] == "hidden"
				applyAppearance(appearance, true)
			}
		case "panel_begin":
			previewPaused = false
			v := editor.begin(appearance)
			sampleMode = 1
			applyAppearance(v, true)
			themes := make([]string, 0, len(glassPresets))
			for _, p := range glassPresets {
				themes = append(themes, p.name)
			}
			r.Result = map[string]any{"config": v, "indicator": indicatorEnabled.Checked(), "themes": themes, "monitors": dashboardMonitors(v), "image": dashboardPanelImage(v, 1)}
		case "panel_live", "panel_preview", "panel_preset", "panel_reset", "panel_save":
			if !editor.active {
				r.Error = "Nexora: panel editor is closed"
				break
			}
			v, err := decodePanelDraft(a[1])
			if err != nil {
				fail(err)
				break
			}
			mode := sampleMode
			if a[0] == "panel_preset" {
				v = applyPreset(v, a[2])
				if v.Theme == "Adaptive" {
					v = systemAdaptive(v)
				}
			} else if a[0] == "panel_reset" {
				v = orbitDefault()
			} else {
				mode, _ = strconv.Atoi(a[2])
				mode = max(0, min(5, mode))
			}
			if a[0] == "panel_save" {
				if err := writePanelAppearance(panelPath(), v); err != nil {
					fail(err)
					break
				}
				editor.finish(true, v)
				applyAppearance(v, false)
				notice(localText("Сохранено"))
			} else {
				sampleMode = mode
				applyAppearance(v, true)
				if a[0] == "panel_live" {
					return r
				}
				r.Result = panelResult(v, mode)
			}
		case "panel_cancel":
			endPreview()
		case "test":
			testOverlay()
		case "zone":
			showZone()
		case "browser_prepare":
			err := installTabs()
			fail(err)
			if err == nil {
				r.Result = filepath.Join(appDir(), extensionDir)
			}
		case "browser_copy", "browser_open", "browser_folder":
			dir := filepath.Join(appDir(), extensionDir)
			if a[0] == "browser_folder" {
				if !launch(dir) {
					r.Error = localText("Не удалось открыть папку загрузок.")
				}
				break
			}
			err := walk.Clipboard().SetText(dir)
			fail(err)
			if err != nil {
				break
			}
			if a[0] == "browser_open" {
				i := 0
				if a[1] == "edge" {
					i = 1
				}
				b := supportedBrowsers[i]
				exe := browserExecutable(b)
				if exe == "" {
					r.Error = fmt.Sprintf(localText("%s не найден. Открой вручную: %s"), b.name, b.page)
					break
				}
				cmd := exec.Command(exe, b.page)
				cmd.Dir = filepath.Dir(exe)
				if err = cmd.Start(); err != nil {
					fail(err)
					break
				}
				cmd.Process.Release()
			}
			notice(localText("Путь скопирован. Вставь его в окно выбора папки."))
		case "language":
			if a[1] != "ru" && a[1] != "en" {
				break
			}
			err := os.MkdirAll(filepath.Dir(languagePath()), 0700)
			if err == nil {
				err = replaceFile(languagePath(), []byte(a[1]))
			}
			fail(err)
			if err == nil {
				savedLanguage = a[1]
			}
		case "toggle":
			if c := map[string]*walk.CheckBox{"hide": hide, "auto": autostart, "indicator": indicatorEnabled, "direct": prewarmEnabled}[a[1]]; c != nil && c.Enabled() {
				c.SetChecked(!c.Checked())
				switch a[1] {
				case "hide":
					applyHide()
				case "auto":
					applyStartup()
				case "indicator":
					applyIndicator()
				case "direct":
					applyPrewarm()
				}
			}
		case "dashboard_hidden":
			if editor.active {
				endPreview()
				host.navigate("settings")
			}
			// Closing child needs only its acknowledgment, not a full state snapshot.
			return r
		case "notice_clear":
			dashboardNotice = ""
		case "exit_request", "exit_confirm":
			if requestExit != nil {
				requestExit(req.Action == "exit_confirm")
			}
			// No final state snapshot (it takes the server lock). If a transfer
			// is active, the existing confirmation view arrives via navigation.
			return r
		}
		var cards [][5]string
		ids := map[string]bool{}
		for _, n := range notes {
			ids[n.ID] = true
		}
		for _, n := range allNotes {
			id := ""
			if ids[n.ID] {
				id = n.ID
			}
			cards = append(cards, [5]string{n.App, n.Title, n.Body, time.UnixMilli(n.Time).Local().Format("15:04"), id})
			if len(cards) >= 100 {
				break
			}
		}
		s.mu.Lock()
		bound := s.identity.Install != ""
		s.mu.Unlock()
		r.State = map[string]any{"remoteEnabled": s.remote.Load() != nil || s.remoteRemembered() || s.remotePending(), "remoteTrusted": s.remoteRemembered(), "remoteShortcut": pcRemote.shortcut, "phone": s.phoneState(), "update": updates, "en": uiEnglish, "language": savedLanguage, "status": status.Text(), "online": statusDot.TextColor() == mdColor(mdSuccess), "cards": cards, "recent": recent, "link": phoneLink, "progress": video.Text(), "incoming": uploadStatus.Text(), "busy": busy, "receiving": receivingNow, "feedback": feedback.Text(), "clipboard": clipboardStatus.Text(), "ip": lanIPBox.Text(), "lan": s.lanActive(), "bound": bound, "hide": hide.Checked(), "direct": prewarmEnabled.Checked(), "indicator": indicatorEnabled.Checked(), "auto": autostart.Checked(), "notice": dashboardNotice, "navigation": host.navigation, "route": host.route}
		return r
	}
	showDashboard := func(route string) {
		if shuttingDown.Load() {
			return
		}
		host.open(route, syncUI, dispatch, endPreview, func() {
			// A startup failure cannot resurrect the legacy window.
			dialog(localText("Не удалось открыть Nexora. Проверь Microsoft Edge WebView2 Runtime и щёлкни по значку Nexora в трее, чтобы повторить запуск."), 16)
		})
	}
	restore := func() { showDashboard("") }
	defer host.stop()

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
		s.phoneNotify = func() {
			syncUI(func() {
				if pop != nil && !pop.disposed {
					_, online := s.radioInfo()
					updateConnection(online && (listening.Load() || s.lanActive()))
				}
			})
		}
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
	openNotes.Triggered().Attach(func() { showDashboard("home") })
	tray.ContextMenu().Actions().Add(openNotes)
	pcRemote.render()
	go pcRemote.watch()
	remoteAction.Triggered().Attach(func() {
		if s.remote.Load() != nil || s.remoteRemembered() || s.remotePending() {
			pcRemote.request("off", "")
		} else {
			showDashboard("home")
		}
	})
	tray.ContextMenu().Actions().Add(remoteAction)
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
		rendererMenu := walk.NewAction()
		rendererMenu.SetText(localText("Графика верхней панели…"))
		rendererMenu.Triggered().Attach(func() { showDashboard("graphics") })
		tray.ContextMenu().Actions().Add(rendererMenu)
	}
	browserSetup := walk.NewAction()
	browserSetup.SetText(localText("Расширение Chrome и Edge"))
	browserSetup.Triggered().Attach(func() { showDashboard("browser") })
	tray.ContextMenu().Actions().Add(browserSetup)
	quick = walk.NewAction()
	quick.SetText(localText("Передача файлов и ссылок"))
	quick.Triggered().Attach(func() {
		showDashboard("home")
	})
	tray.ContextMenu().Actions().Add(quick)
	clipAction := walk.NewAction()
	clipAction.SetText(localText("Отправить буфер на телефон"))
	clipAction.Triggered().Attach(sendClip)
	tray.ContextMenu().Actions().Add(clipAction)
	requestExit = func(confirmed bool) {
		if shuttingDown.Load() {
			return
		}
		receiving := false
		if s.mu.TryLock() {
			receiving = s.upload != nil
			s.mu.Unlock()
		}
		if !confirmed && (busy || receiving) {
			showDashboard("exit")
			return
		}
		if !shuttingDown.CompareAndSwap(false, true) {
			return
		}
		// Stop active commands/connections immediately; ordinary window
		// dismissal does not enter this block and keeps synchronization alive.
		s.stopRemote()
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
		dockPhone = phoneSnapshot{}
		panelConnection.update(false, false, time.Now(), true)
		tray.SetVisible(false)
		m.Hide()
		// Keep the main HWND alive until its message loop exits and deferred
		// owners release the auxiliary windows, timer and native resources.
		walk.App().Exit(0)
	}
	exit := walk.NewAction()
	exit.SetText(localText("Выйти"))
	go cleanStaging()
	var checkLater func()
	checkLater = func() {
		syncUI(func() {
			if shuttingDown.Load() {
				return
			}
			if updates.Auto {
				updates.check(syncUI)
			}
			time.AfterFunc(6*time.Hour, checkLater)
		})
	}
	time.AfterFunc(6*time.Second, checkLater)
	exit.Triggered().Attach(func() { requestExit(false) })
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
	m.Closing().Attach(func(prevent *bool, reason walk.CloseReason) { *prevent = true; requestExit(false) })

	s.mu.Lock()
	s.photoReceived = func(path, install string) {
		go func() {
			raw := decodePhoto(path)
			syncUI(func() {
				s.mu.Lock()
				valid := install != "" && s.identity.Install == install
				s.mu.Unlock()
				if !valid {
					return
				}
				if len(raw) > 0 && clipBitmap(uintptr(m.Handle()), raw, 1) == 1 {
					clipboardStatus.SetText("Фото скопировано · Ctrl+V")
				} else {
					clipboardStatus.SetText("Фото сохранено без копирования в буфер")
				}
			})
		}()
	}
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
			receivingNow = active
			uploadStatus.SetText(msg)
			cancelReceiveButton.SetVisible(active)
			if edge != nil {
				edge.uploadStatus(msg, active)
			}
		})
	}
	checkingFiles := false
	scanFiles := func() {
		if checkingFiles {
			return
		}
		snapshot := receivedSnapshot(allNotes)
		if len(snapshot) == 0 {
			return
		}
		checkingFiles = true
		go func() {
			checked := make([]Note, len(snapshot))
			for i, n := range snapshot {
				checked[i], _ = checkReceived(n)
			}
			syncUI(func() {
				checkingFiles = false
				for i, n := range snapshot {
					applyFiles(n, checked[i])
				}
			})
		}()
	}
	s.uploadNotice = func(name, path, batch string) {
		syncUI(func() {
			record(name)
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
			n := addReceived(allNotes, id, path, time.Now().UnixMilli())
			allNotes = mergeNotification(allNotes, n)
			refreshLog()
			watchFolder()
			action := func() {
				idx := selectedNoteIndex(allNotes, id)
				if idx < 0 {
					return
				}
				old := allNotes[idx]
				next, exists := checkReceived(old)
				applyFiles(old, next)
				if exists {
					openReceived()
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
	s.mu.Unlock()
	s.share = func(link string) {
		syncUI(func() {
			record(link)
			phoneLink = link
			linkAction.SetEnabled(validLink(link))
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
	s.dismissNotes = func(ids map[string]bool) {
		syncUI(func() {
			oldCount := len(allNotes)
			allNotes = withoutDismissed(allNotes, ids)
			notes = withoutDismissed(notes, ids)
			if ids[selected] {
				selected = ""
			}
			if ids[pending] {
				pending = ""
				feedback.SetText("")
			}
			for id := range ids {
				delete(pendingPopup, id)
			}
			if edge != nil {
				edge.phoneDismissed(ids, allNotes)
			}
			if pop != nil {
				// Closing and refreshing can both save a draft. Revoke the reply first.
				pop.active = notes
				if pop.removing != "" && ids[pop.removing] {
					pop.removing = ""
				}
				if pop.sourceEvent != nil && ids[pop.sourceEvent.ID] {
					pop.sourceEvent = nil
				}
				if pop.win.Visible() && !pop.history && ids[pop.selected] {
					pop.hide()
				}
				for id := range ids {
					delete(pop.drafts, id)
					delete(pop.pending, id)
					delete(pop.results, id)
				}
			}
			if oldCount != len(allNotes) {
				refreshLog()
				refresh()
			}
			if edge != nil {
				edge.tick(time.Now())
			}
		})
	}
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
				scanFiles()
				if p.enabled {
					if p.nearby(now) && nearPublisher.label() == "" && !idle {
						if why := directReason(b, ok); why != "" {
							proximityText += " · " + why
						}
					}
				}
				if s.lanActive() {
					nearStatus = localText("Локальная сеть · Wi-Fi / Ethernet")
					prewarmStatus = localText("Wi-Fi Direct не используется")
					wakeStatus = localText("Bluetooth не используется")
					prewarmEnabled.SetVisible(false)
				} else {
					if linked && b.bleData && !prewarmEnabled.Checked() {
						proximityText = "BLE · GATT"
					}
					nearStatus = proximityText
					prewarmStatus = "Wi-Fi Direct · " + nearPublisher.label()
					wakeStatus = "GATT · " + wakeText
					prewarmEnabled.SetVisible(true)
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
	if startupErr != nil {
		dashboardNotice = startupErr.Error()
	}
	if tabsError != nil {
		dashboardNotice = tabsError.Error()
	}
	if !startInTray {
		s.mu.Lock()
		unbound := s.identity.Install == ""
		s.mu.Unlock()
		route := "home"
		if unbound {
			route = "settings"
		}
		syncUI(func() { showDashboard(route) })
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
