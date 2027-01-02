package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"github.com/lxn/walk"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

type winRemote struct {
	server                    *Server
	names                     sync.Map
	invoke, music, folderPath uintptr
	revoke                    windows.Handle
	captureOwner              string
	captureLock               sync.Mutex
	captureSeq                uint64
	captureIdle               *time.Timer
	desktopMu                 sync.Mutex
	desktopHash               [32]byte
	desktopJPEG               []byte
	desktopRaw                []byte
}

var remoteUser = windows.NewLazySystemDLL("user32.dll")
var remotePrompt = remoteUser.NewProc("MessageBoxTimeoutW")

func wRemote(s string) *uint16 { v, _ := windows.UTF16PtrFromString(s); return v }
func rwptr(p *uint16) uintptr  { return uintptr(unsafe.Pointer(p)) }
func newWinRemote(s *Server) *winRemote {
	if _, e := loadRadio(); e != nil {
		return nil
	}
	w := &winRemote{server: s}
	for name, ptr := range map[string]*uintptr{"NX_Remote": &w.invoke, "NX_RemoteMusic": &w.music, "NX_RemoteFolder": &w.folderPath} {
		v, e := windows.GetProcAddress(nativeModule, name)
		if e != nil {
			return nil
		}
		*ptr = v
	}
	ev, e := windows.CreateEvent(nil, 1, 0, nil)
	if e != nil {
		return nil
	}
	w.revoke = ev
	runtime.SetFinalizer(w, func(p *winRemote) { windows.CloseHandle(p.revoke) })
	return w
}
func (w *winRemote) revokeNative() { windows.SetEvent(w.revoke) }

func (s *Server) platformRemote() remoteNative {
	if w := newWinRemote(s); w != nil {
		return w
	}
	return nil
}

// One emergency shortcut for the whole *owner permission*, including time
// between connections. Its lifetime is deliberately independent of link idle.
type remotePanel struct {
	s        *Server
	m        *walk.MainWindow
	tray     *walk.NotifyIcon
	action   *walk.Action
	syncUI   func(func())
	ctx      context.Context
	end      context.CancelFunc
	hotkey   context.CancelFunc
	done     chan struct{}
	shortcut bool
	prompt   remoteConsent
}

func remoteLang(ru, en string) string {
	if uiEnglish {
		return en
	}
	return ru
}
func (p *remotePanel) close() {
	p.end()
	if p.hotkey != nil {
		p.hotkey()
		<-p.done
	}
}
func (p *remotePanel) watch() {
	for {
		select {
		case <-p.ctx.Done():
			return
		case <-p.s.remoteUpdates:
			p.syncUI(p.render)
		}
	}
}
func (p *remotePanel) warnStore() {
	walk.MsgBox(p.m, "Nexora · Экран ПК", remoteLang("Доступ остановлен, но отзыв не сохранён. Не перезапускайте Nexora до отзыва доступа или нового сопряжения.", "Sharing stopped, but revocation could not be saved. Revoke again or re-pair before restarting Nexora."), walk.MsgBoxIconWarning)
}
func (p *remotePanel) render() {
	if p.ctx.Err() != nil {
		return
	}
	active := p.s.remoteRemembered() || p.s.remote.Load() != nil || p.s.remotePending()
	if active && p.hotkey == nil {
		ctx, end := context.WithCancel(p.ctx)
		p.hotkey = end
		reg := make(chan bool, 1)
		done := make(chan struct{})
		p.done = done
		go func() {
			defer close(done)
			remoteHotkey(ctx, reg, func() {
				if p.s.revokeRemoteTrust() != nil {
					p.syncUI(p.warnStore)
				}
			})
		}()
		p.shortcut = <-reg
	}
	if !active && p.hotkey != nil {
		p.hotkey()
		<-p.done
		p.hotkey = nil
		p.shortcut = false
	}
	if active {
		p.action.SetText(remoteLang("■  Экран ПК · Отозвать доступ", "■  PC screen · Revoke access"))
		tip := remoteLang("Nexora · Управление с телефона разрешено", "Nexora · Phone control enabled")
		if p.shortcut {
			tip += " · Ctrl+Alt+F9"
		}
		p.tray.SetToolTip(tip)
	} else {
		p.action.SetText(remoteLang("Экран ПК · Настроить доступ", "PC screen · Manage access"))
		p.tray.SetToolTip("Nexora")
	}
}
func (p *remotePanel) prepare(mode string) (any, error) {
	p.prompt = remoteConsent{}
	if mode != "on" && mode != "always" {
		return nil, errDenied
	}
	s := p.s
	s.mu.Lock()
	id := s.identity
	s.mu.Unlock()
	if id.Install == "" || id.trustTag() == "" {
		return nil, fmt.Errorf("%s", remoteLang("Сначала выполните сопряжение", "Pair the phone first"))
	}
	if id.trustedRemote() || (mode == "on" && s.remote.Load() != nil) {
		return nil, errStale
	}
	sys := s.platformRemote()
	if sys == nil || !sys.unlocked() {
		return nil, fmt.Errorf("%s", remoteLang("Разблокируйте ПК и запустите Nexora без прав администратора", "Unlock the PC and run Nexora without elevation"))
	}
	p.prompt = remoteConsent{mode: mode, id: id, nonce: secret(24), until: time.Now().Add(90 * time.Second)}
	return map[string]string{"nonce": p.prompt.nonce, "phone": cutRemote(id.Model, 48), "mode": mode}, nil
}

func (p *remotePanel) request(mode, nonce string) string {
	s := p.s
	if mode == "cancel" {
		if nonce == p.prompt.nonce {
			p.prompt = remoteConsent{}
		}
		return ""
	}
	if mode == "off" {
		p.prompt = remoteConsent{}
		if s.revokeRemoteTrust() != nil {
			p.warnStore()
		}
		p.render()
		return remoteLang("Экран ПК · Доступ отозван", "PC screen · Access revoked")
	}
	s.mu.Lock()
	id := s.identity
	s.mu.Unlock()
	if !p.prompt.take(mode, nonce, id, time.Now()) {
		return remoteLang("Запрос устарел. Откройте настройки доступа ещё раз.", "Request expired. Open sharing settings again.")
	}
	sys := s.platformRemote()
	if sys == nil || !sys.unlocked() {
		return remoteLang("Сеанс Windows заблокирован", "Windows is locked")
	}
	if mode == "always" {
		if err := s.setRemoteTrust(id, true); err != nil {
			return remoteLang("Не удалось сохранить разрешение. Проверьте сопряжение и повторите.", "Permission was not saved. Check the pairing and try again.")
		}
	} else if !s.startRemote(id, sys) {
		return remoteLang("Экран ПК · Недоступно", "Экран ПК · Unavailable")
	}
	p.render()
	if !p.shortcut {
		return remoteLang("Доступ разрешён. Ctrl+Alt+F9 недоступно. Для остановки используйте меню в трее.", "Sharing enabled. Ctrl+Alt+F9 unavailable. Use the tray menu to revoke.")
	}
	return "Экран ПК · " + cutRemote(id.Model, 48)
}
func remoteHotkey(ctx context.Context, registered chan<- bool, emergency func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var msg win.MSG
	win.PeekMessage(&msg, 0, 0, 0, 0)
	ok, _, _ := remoteUser.NewProc("RegisterHotKey").Call(0, 0x431, 0x4003, 0x78)
	registered <- ok != 0
	if ok == 0 {
		return
	}
	defer remoteUser.NewProc("UnregisterHotKey").Call(0, 0x431)
	stop := endRemotePump(ctx)
	defer stop()
	for win.GetMessage(&msg, 0, 0, 0) > 0 {
		if msg.Message == 0x312 && msg.WParam == 0x431 {
			emergency()
		}
	}
}
func endRemotePump(ctx context.Context) func() bool {
	tid := windows.GetCurrentThreadId()
	return context.AfterFunc(ctx, func() { remoteUser.NewProc("PostThreadMessageW").Call(uintptr(tid), 0x12, 0, 0) })
}
func (w *winRemote) call(op string, t remoteTarget, id, text string, x, y, cap int) ([]byte, bool) {
	var buf []byte
	if op == "screen" {
		if len(w.desktopRaw) != cap {
			w.desktopRaw = make([]byte, cap)
		}
		buf = w.desktopRaw
	} else {
		buf = make([]byte, max(cap, 1))
	}
	a, b, c, d := wRemote(op), wRemote(t.identity), wRemote(id), wRemote(text)
	if a == nil || b == nil || c == nil || d == nil {
		return nil, false
	}
	n, _, _ := syscall.SyscallN(w.invoke, rwptr(a), uintptr(t.handle), rwptr(b), rwptr(c), rwptr(d), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(x), uintptr(y), uintptr(w.revoke))
	runtime.KeepAlive(a)
	runtime.KeepAlive(b)
	runtime.KeepAlive(c)
	runtime.KeepAlive(d)
	runtime.KeepAlive(w)
	if n == 0 || n > uintptr(len(buf)) {
		return nil, false
	}
	if n == 1 && buf[0] == 0 {
		return nil, true
	}
	return buf[:n], true
}
func (w *winRemote) unlocked() bool {
	_, ok := w.call("safe", remoteTarget{}, "", "", 0, 0, 1)
	return ok
}
func (w *winRemote) source(ip string) string { return wifiInfoModeLAN(ip) }
func (w *winRemote) confirm(ctx context.Context, label string) bool {
	if ctx.Err() != nil || !w.unlocked() || remotePrompt.Find() != nil {
		return false
	}
	a, b := wRemote("Экран ПК\n\n"+label+"\n\nРазрешить это действие? / Allow this action?"), wRemote("Nexora · Экран ПК")
	if a == nil {
		return false
	}
	r, _, _ := remotePrompt.Call(0, rwptr(a), rwptr(b), 0x40000|0x10000|0x100|0x30|4, 0, 18000)
	runtime.KeepAlive(a)
	runtime.KeepAlive(b)
	return r == 6 && ctx.Err() == nil && w.unlocked()
}

// A static callback is shared by all sessions. Neither a goroutine nor a
// callback registration is allocated for each window event.
var remoteHooks sync.Map
var remoteHookCallback = windows.NewCallback(func(h, event, hwnd, obj, child, tid, at uintptr) uintptr {
	if hwnd != 0 && (event == 3 || int32(obj) == 0 || int32(obj) == -4) {
		if f, ok := remoteHooks.Load(h); ok {
			f.(func())()
		}
	}
	return 0
})

func (w *winRemote) watch(ctx context.Context, signal func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var msg win.MSG
	win.PeekMessage(&msg, 0, 0, 0, 0)
	stop := endRemotePump(ctx)
	defer stop()
	for _, r := range [][2]uintptr{{3, 3}, {0x8000, 0x8003}, {0x800a, 0x800a}, {0x800c, 0x800c}} {
		h, _, _ := remoteUser.NewProc("SetWinEventHook").Call(r[0], r[1], 0, remoteHookCallback, 0, 0, 2)
		if h != 0 {
			remoteHooks.Store(h, signal)
			defer remoteHooks.Delete(h)
			defer remoteUser.NewProc("UnhookWinEvent").Call(h)
		}
	}
	for win.GetMessage(&msg, 0, 0, 0) > 0 {
		win.TranslateMessage(&msg)
		win.DispatchMessage(&msg)
	}
}

func windowsRoot(id *windows.KNOWNFOLDERID) string { p, _ := windows.KnownFolderPath(id, 0); return p }
func (w *winRemote) watchFolder(ctx context.Context, dir string, notify func()) {
	if !w.localPath(dir) {
		return
	}
	h, err := windows.FindFirstChangeNotification(dir, false, windows.FILE_NOTIFY_CHANGE_FILE_NAME|windows.FILE_NOTIFY_CHANGE_DIR_NAME|windows.FILE_NOTIFY_CHANGE_LAST_WRITE|windows.FILE_NOTIFY_CHANGE_SIZE)
	if err != nil {
		return
	}
	defer windows.FindCloseChangeNotification(h)
	wake, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return
	}
	stopped := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { windows.SetEvent(wake); close(stopped) })
	defer func() {
		if !stop() {
			<-stopped
		}
		windows.CloseHandle(wake)
	}()
	for ctx.Err() == nil {
		state, e := windows.WaitForMultipleObjects([]windows.Handle{wake, h}, false, windows.INFINITE)
		if e != nil || state != windows.WAIT_OBJECT_0+1 {
			return
		}
		if windows.FindNextChangeNotification(h) != nil {
			return
		}
		notify()
	}
}

func (w *winRemote) home() ([]remoteTarget, error) {
	b, ok := w.call("home", remoteTarget{}, "", "", 0, 0, 256<<10)
	if !ok {
		return nil, errMissing
	}
	var out []remoteTarget
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Split(line, "\t")
		if len(f) != 6 {
			continue
		}
		h, e := strconv.ParseUint(f[0], 10, 64)
		if e != nil || h == 0 {
			continue
		}
		name := w.applicationName(f[2], f[5])
		t := remoteTarget{path: f[2], ref: f[5], identity: f[1], handle: h}
		actions := "focus min max restore close"
		if t.ref == "explorer" {
			actions = "explore " + actions
		} else if t.ref == "browser" {
			actions = "browser " + actions
		} else {
			actions = "inspect " + actions
		}
		detail := f[3]
		if detail == name || t.ref == "browser" {
			detail = ""
		}
		state := map[string]string{"active": "●", "min": "—", "max": "▣", "open": "○"}[f[4]]
		t.remoteRow = remoteRow{ID: remoteID("window", f[0], f[1]), Kind: "window", Name: name, Sub: state + " " + detail, Icon: remoteID("icon", t.path), Active: f[4] == "active", Actions: actions}
		out = append(out, t)
		if len(out) == 72 {
			break
		}
	}
	// A separate canonical entry also works without a .lnk or with a
	// pinned profile/PWA. Never resolve a phone-provided application path.
	for _, chrome := range chromeInstallPaths() {
		f, e := os.Lstat(chrome)
		if e != nil || !f.Mode().IsRegular() || !w.localPath(chrome) {
			continue
		}
		t := remoteTarget{path: chrome, ref: "installedChrome", stamp: f.ModTime().UnixNano()}
		t.remoteRow = remoteRow{ID: remoteID("installedChrome", chrome), Kind: "installed", Name: "Google Chrome", Icon: remoteID("icon", chrome), Actions: "launch"}
		out = append(out, t)
		break
	}
	pins := windowsRoot(windows.FOLDERID_RoamingAppData)
	if pins != "" {
		pins = filepath.Join(pins, "Microsoft", "Internet Explorer", "Quick Launch", "User Pinned", "TaskBar")
	}
	for _, group := range []struct{ dir, kind string }{{pins, "pin"}, {windowsRoot(windows.FOLDERID_Desktop), "desktop"}, {windowsRoot(windows.FOLDERID_PublicDesktop), "desktop"}} {
		if group.dir == "" || !w.localPath(group.dir) {
			continue
		}
		folder, e := os.Open(group.dir)
		if e != nil {
			continue
		}
		entries, _ := folder.ReadDir(300)
		folder.Close()
		for _, f := range entries {
			ext := strings.ToLower(filepath.Ext(f.Name()))
			if ext != ".lnk" && ext != ".exe" || f.IsDir() || f.Type()&os.ModeSymlink != 0 {
				continue
			}
			path := filepath.Join(group.dir, f.Name())
			fi, e := f.Info()
			if e != nil || !fi.Mode().IsRegular() || !w.localPath(path) {
				continue
			}
			name := strings.TrimSuffix(f.Name(), filepath.Ext(f.Name()))
			t := remoteTarget{path: path, stamp: fi.ModTime().UnixNano()}
			t.remoteRow = remoteRow{ID: remoteID(group.kind, path, strconv.FormatInt(t.stamp, 10)), Kind: group.kind, Name: name, Icon: remoteID("icon", path), Actions: "launch"}
			out = append(out, t)
			if len(out) >= 180 {
				return out, nil
			}
		}
	}
	return out, nil
}
func (w *winRemote) windows(target remoteTarget, verb, arg string) error {
	_, ok := w.call(verb, target, "", arg, 0, 0, 1)
	if !ok {
		return errMissing
	}
	return nil
}
func (w *winRemote) inspect(t remoteTarget) ([]remoteTarget, error) {
	data, ok := w.call("inspect", t, "", "", 0, 0, 512<<10)
	if !ok {
		if _, valid := w.call("exists", t, "", "", 0, 0, 1); valid {
			return nil, nil
		}
		return nil, errMissing
	}
	var out []remoteTarget
	for _, line := range strings.Split(string(data), "\n") {
		if line == "!partial" {
			out = append(out, remoteTarget{remoteRow: remoteRow{Kind: "_uia_limit"}})
			continue
		}
		a := strings.Split(line, "\t")
		if len(a) != 7 {
			continue
		}
		name := a[2]
		if name == "" {
			name = map[string]string{"edit": "Поле ввода", "list": "Прокрутка", "menu": "Меню"}[a[1]]
			if name == "" {
				name = a[1]
			}
		}
		out = append(out, remoteTarget{ref: a[0], box: controlBox(a[6]), remoteRow: remoteRow{ID: remoteID("control", t.ID, a[0]), Kind: a[1], Name: name, Actions: a[3], Off: a[4] != "1", Active: a[5] == "1"}})
	}
	return out, nil
}
func (w *winRemote) control(win, t remoteTarget, op, text string) error {
	_, ok := w.call(op, win, t.ref, text, 0, 0, 1)
	if !ok {
		return errStale
	}
	return nil
}
func remoteImage(raw []byte, icon bool) []byte {
	if len(raw) < 12 {
		return nil
	}
	w, h := int(binary.LittleEndian.Uint32(raw)), int(binary.LittleEndian.Uint32(raw[4:]))
	if w < 1 || w > 1440 || h < 1 || h > 1440 || len(raw) != 8+4*w*h {
		return nil
	}
	p := raw[8:]
	var alpha byte
	for i := 0; i < len(p); i += 4 {
		p[i], p[i+2] = p[i+2], p[i]
		alpha |= p[i+3]
		if !icon {
			p[i+3] = 255
		}
	}
	if icon && alpha == 0 {
		for i := 3; i < len(p); i += 4 {
			p[i] = 255
		}
	}
	im := &image.RGBA{Pix: p, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}
	var b bytes.Buffer
	if icon {
		png.Encode(&b, im)
	} else {
		jpeg.Encode(&b, im, &jpeg.Options{Quality: 67})
		if b.Len() > 480<<10 {
			b.Reset()
			jpeg.Encode(&b, im, &jpeg.Options{Quality: 35})
		}
	}
	return b.Bytes()
}
func (w *winRemote) picture(t remoteTarget, x, y int, tap bool) ([]byte, error) {
	if tap {
		if _, ok := w.call("tap", t, "", "", x, y, 1); !ok {
			return nil, errDenied
		}
		return nil, nil
	}
	token := "probe-" + strconv.FormatUint(captureSequence.Add(1), 10)
	defer w.stopPicture(t, token)
	return w.readPicture(t, token)
}
func (w *winRemote) icon(t remoteTarget) []byte { return w.iconAt(t, 96) }
func (w *winRemote) iconAt(t remoteTarget, size int) []byte {
	n := remoteIconEdge(size)
	if !w.localPath(t.path) {
		return nil
	}
	b, _ := w.call("icon", t, "", t.path, n, 0, 8+n*n*4)
	return remoteImage(b, true)
}
func (w *winRemote) folder(t remoteTarget) string {
	out := make([]uint16, 2048)
	n, _, _ := syscall.SyscallN(w.folderPath, uintptr(t.handle), uintptr(unsafe.Pointer(&out[0])), uintptr(len(out)))
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(out)
}
func (w *winRemote) localPath(path string) bool {
	if !filepath.IsAbs(path) || len(filepath.VolumeName(path)) != 2 {
		return false
	}
	root := filepath.VolumeName(path) + "\\"
	typ := windows.GetDriveType(wRemote(root))
	if typ != windows.DRIVE_FIXED && typ != windows.DRIVE_REMOVABLE {
		return false
	}
	for cur := filepath.Clean(path); cur != root; cur = filepath.Dir(cur) {
		p := wRemote(cur)
		if p == nil {
			return false
		}
		attr, e := windows.GetFileAttributes(p)
		if e != nil || attr&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || filepath.Dir(cur) == cur {
			return false
		}
	}
	return true
}

// Hidden or system content should not appear in the Files adapter, even when
// the user approves a whole drive. Shell shortcut discovery has its own policy.
func (w *winRemote) visibleFile(path string) bool {
	root := filepath.VolumeName(path) + "\\"
	for cur := filepath.Clean(path); cur != root; cur = filepath.Dir(cur) {
		attr, err := windows.GetFileAttributes(wRemote(cur))
		if err != nil || attr&(windows.FILE_ATTRIBUTE_HIDDEN|windows.FILE_ATTRIBUTE_SYSTEM|windows.FILE_ATTRIBUTE_REPARSE_POINT) != 0 || filepath.Dir(cur) == cur {
			return false
		}
	}
	return true
}
func (w *winRemote) roots() []string {
	var result []string
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Documents, windows.FOLDERID_Downloads, windows.FOLDERID_Desktop, windows.FOLDERID_Pictures, windows.FOLDERID_Music, windows.FOLDERID_Videos} {
		p := windowsRoot(id)
		if p != "" && w.localPath(p) {
			result = append(result, p)
		}
	}
	mask, _ := windows.GetLogicalDrives()
	for c := 0; c < 26; c++ {
		p := string(rune('A'+c)) + ":\\"
		if mask&(1<<c) != 0 && w.localPath(p) {
			result = append(result, p)
		}
	}
	return result
}

func chromeInstallPaths() []string {
	var paths []string
	for _, base := range []*windows.KNOWNFOLDERID{windows.FOLDERID_ProgramFiles, windows.FOLDERID_ProgramFilesX86, windows.FOLDERID_LocalAppData} {
		if root := windowsRoot(base); root != "" {
			paths = append(paths, filepath.Join(root, "Google", "Chrome", "Application", "chrome.exe"))
		}
	}
	return paths
}

func (w *winRemote) launchChrome(path string) error {
	if !w.localPath(path) {
		return errRemoteManual
	}
	for _, candidate := range chromeInstallPaths() {
		if strings.EqualFold(candidate, path) {
			if _, ok := w.call("verifyChrome", remoteTarget{}, "", candidate, 0, 0, 1); !ok {
				return fmt.Errorf("chrome_signature")
			}
			return w.open(candidate)
		}
	}
	return errRemoteManual
}

// Do not run an arbitrary .exe, scripts, shortcut arguments, working directory
// or "Run as administrator" flags using a standing phone grant. Only the exact
// plain executable at a known system-controlled install path is launched.
func (w *winRemote) trustedLaunch(t remoteTarget) error {
	if t.Kind == "installed" && t.ref == "installedChrome" {
		return w.launchChrome(t.path)
	}
	if (t.Kind != "pin" && t.Kind != "desktop") || !w.localPath(t.path) || !strings.EqualFold(filepath.Ext(t.path), ".lnk") {
		return errRemoteManual
	}
	raw, ok := w.call("shortcutTarget", remoteTarget{}, "", t.path, 0, 0, 64<<10)
	if !ok || len(raw) == 0 {
		return errRemoteManual
	}
	rawTarget := string(raw)
	target := filepath.Clean(strings.TrimPrefix(rawTarget, "args:"))
	if strings.EqualFold(filepath.Base(target), "chrome.exe") {
		return w.launchChrome(target)
	}
	if strings.HasPrefix(rawTarget, "args:") || !w.localPath(target) {
		return errRemoteManual
	}
	system, _ := windows.GetSystemDirectory()
	for _, name := range []string{"notepad.exe", "calc.exe", "mspaint.exe"} {
		if system != "" && strings.EqualFold(target, filepath.Join(system, name)) {
			return w.open(target)
		}
	}
	for _, base := range []*windows.KNOWNFOLDERID{windows.FOLDERID_ProgramFiles, windows.FOLDERID_ProgramFilesX86} {
		dir := windowsRoot(base)
		if dir == "" {
			continue
		}
		for _, sub := range []string{`Google\Chrome\Application\chrome.exe`, `Microsoft\Edge\Application\msedge.exe`, `Mozilla Firefox\firefox.exe`, `VideoLAN\VLC\vlc.exe`, `BraveSoftware\Brave-Browser\Application\brave.exe`} {
			if strings.EqualFold(target, filepath.Join(dir, sub)) {
				return w.open(target)
			}
		}
	}
	return errRemoteManual
}
func (w *winRemote) open(p string) error {
	if !w.localPath(p) {
		return errDenied
	}
	return w.windows(remoteTarget{}, "open", p)
}
func (w *winRemote) media(op string) error {
	if !mediaVerb(op) || !w.unlocked() {
		return errDenied
	}
	if op == "play" || op == "next" || op == "prev" {
		v := wRemote(op)
		r, _, _ := syscall.SyscallN(w.music, rwptr(v), 0, 0)
		runtime.KeepAlive(v)
		if r != 0 {
			return nil
		}
	}
	return w.windows(remoteTarget{}, op, "")
}
func (w *winRemote) track() string {
	buf := make([]uint16, 512)
	v := wRemote("now")
	n, _, _ := syscall.SyscallN(w.music, rwptr(v), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	runtime.KeepAlive(v)
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}
func (w *winRemote) send(ctx context.Context, path string, report func(string)) error {
	return w.server.sendRoutedFile(ctx, path, addresses(), wifiRoutes(), false, false, report)
}

// Resolve the localized display name on the PC rather than deriving every
// label from a process basename. Never fetch metadata from a network share.
func (w *winRemote) applicationName(path, kind string) string {
	if kind == "explorer" {
		return localText("Проводник")
	}
	if v, ok := w.names.Load(path); ok {
		return v.(string)
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if w.localPath(path) {
		if title := remoteDescription(path); title != "" {
			name = title
		}
	}
	w.names.Store(path, name)
	return name
}
func remoteDescription(path string) string {
	size, err := windows.GetFileVersionInfoSize(path, nil)
	if err != nil || size < 8 || size > 1<<20 {
		return ""
	}
	buf := make([]byte, size)
	base := unsafe.Pointer(&buf[0])
	if windows.GetFileVersionInfo(path, 0, size, base) != nil {
		return ""
	}
	var lang *uint16
	var n uint32
	if windows.VerQueryValue(base, "\\VarFileInfo\\Translation", unsafe.Pointer(&lang), &n) != nil || n < 4 || lang == nil {
		return ""
	}
	pair := unsafe.Slice(lang, 2)
	key := fmt.Sprintf("\\StringFileInfo\\%04x%04x\\FileDescription", pair[0], pair[1])
	var text *uint16
	if windows.VerQueryValue(base, key, unsafe.Pointer(&text), &n) != nil || text == nil || n < 2 || n > 256 {
		return ""
	}
	name := cutRemote(windows.UTF16ToString(unsafe.Slice(text, int(n))), 70)
	runtime.KeepAlive(buf)
	return name
}
func (w *winRemote) desktop(op, text string, x, y int) ([]byte, bool) {
	if op == "cursor" {
		return w.call(op, remoteTarget{}, "", "", 0, 0, 8)
	}
	if op != "screen" {
		return w.call(op, remoteTarget{}, "", text, x, y, 1)
	}
	w.desktopMu.Lock()
	defer w.desktopMu.Unlock()
	b, ok := w.call(op, remoteTarget{}, "", "", x, y, 8+1440*1440*4)
	if !ok {
		return nil, false
	}
	hash := sha256.Sum256(b)
	if hash != w.desktopHash {
		w.desktopJPEG = remoteImage(b, false)
		w.desktopHash = hash
	}
	return w.desktopJPEG, true
}
func (w *winRemote) clearDesktop() {
	w.desktopMu.Lock()
	defer w.desktopMu.Unlock()
	clear(w.desktopRaw)
	w.desktopRaw = nil
	w.desktopJPEG = nil
	w.desktopHash = [32]byte{}
}

func (w *winRemote) rawScreen(edge int, spare []byte) ([]byte, bool) {
	w.desktopMu.Lock()
	defer w.desktopMu.Unlock()
	if cap(spare) >= 8+1440*1440*4 {
		w.desktopRaw = spare[:8+1440*1440*4]
	}
	b, ok := w.call("screen", remoteTarget{}, "", "", edge, 1, 8+1440*1440*4)
	if !ok {
		return nil, false
	}
	// Transfer ownership to this session. Another connection may start during a capture.
	w.desktopRaw = nil
	return b, true
}
