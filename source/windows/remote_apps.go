package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
)

func remoteID(fields ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(fields, "\x00")))
	return base64.RawURLEncoding.EncodeToString(sum[:15])
}
func (d *remoteDesk) watchView() {
	name := d.view
	if name == "files" {
		name += d.file.dir
	}
	if d.watched == name {
		return
	}
	if d.stopWatch != nil {
		d.stopWatch()
		d.stopWatch = nil
	}
	d.watched = name
	ctx, cancel := context.WithCancel(d.ctx)
	d.stopWatch = cancel
	switch d.view {
	case "controls", "home":
		go d.g.native.watch(ctx, d.g.signal)
	case "files":
		if w, ok := d.g.native.(interface {
			watchFolder(context.Context, string, func())
		}); ok && d.file.dir != "" {
			go w.watchFolder(ctx, d.file.dir, d.g.signal)
		}
	}
}
func (d *remoteDesk) snapshot() ([]remoteTarget, error) {
	d.next = time.Now().Add(5 * time.Second)
	d.status = ""
	if msg, ok := d.g.report.Load().(string); ok {
		d.status = msg
	}
	switch d.view {
	case "home":
		d.title = ""
		return d.g.native.home()
	case "controls":
		d.title = d.window.Name
		d.next = time.Now().Add(2500 * time.Millisecond)
		items, err := d.g.native.inspect(d.window)
		// Never run expensive provider scans back to back on a quiet window.
		d.next = time.Now().Add(2500 * time.Millisecond)
		if err != nil {
			return nil, err
		}
		return d.controlPageRows(items), nil
	case "files":
		d.next = time.Now().Add(9 * time.Second)
		return d.fileRows()
	case "browser":
		d.title = "Chrome / Edge"
		if d.browser = d.g.tabs.Load(); d.browser == nil {
			return nil, nil
		}
		return d.browser.rows(), nil
	case "player":
		d.title = cutRemote(d.g.native.track(), 120)
		d.next = time.Now().Add(3 * time.Second)
		return nil, nil
	case "picture":
		d.title = d.window.Name
		return nil, nil
	}
	return nil, errStale
}
func (d *remoteDesk) frame(q remoteRequest) map[string]string {
	if !d.approved || q.Rev != d.rev || d.view != "picture" || !d.alive() {
		return remoteError("declined")
	}
	if q.Op == "tap" && d.g.id.trustedRemote() {
		return remoteError("manual")
	}
	if q.Op == "tap" && (q.X < 0 || q.Y < 0 || q.X >= 10000 || q.Y >= 10000) {
		return remoteError("invalid")
	}
	if d.firstFrame.IsZero() {
		d.firstFrame = time.Now()
	}
	img, err := d.readPicture(q)
	if err != nil {
		switch code := err.Error(); code {
		case "frame_pending":
			if d.lastImage == ([32]byte{}) && time.Since(d.firstFrame) > 5*time.Second {
				return d.frameFailure("capture_timeout")
			}
			return map[string]string{"ID": "remote", "Same": "1"}
		case "capture_sensitive", "capture_tree", "capture_limit", "capture_access", "capture_focus", "capture_unsupported", "capture_unavailable", "capture_size", "capture_geometry", "capture_blank":
			return d.frameFailure(code)
		default:
			return d.frameFailure("protected")
		}
	}
	if q.Op == "tap" {
		return map[string]string{"ID": "remote", "Same": "1"}
	}
	if len(img) == 0 || len(img) > 480<<10 {
		return d.frameFailure("capture_unavailable")
	}
	h := sha256.Sum256(img)
	if h == d.lastImage {
		return map[string]string{"ID": "remote", "Same": "1"}
	}
	d.lastImage = h
	return d.binary(img, "Frame")
}
func (d *remoteDesk) action(q remoteRequest) error {
	if d.view == "picture" && (q.Op == "controls" || q.Op == "pick") {
		if !d.approved || !d.alive() {
			return errDenied
		}
		if q.Op == "pick" {
			if d.lastImage == ([32]byte{}) || q.X < 0 || q.X >= 10000 || q.Y < 0 || q.Y >= 10000 {
				return errors.New("invalid")
			}
			d.point = &[2]int{q.X, q.Y}
			d.controlSearch, d.controlMode, d.selectedControl = "", "", ""
			d.controlPage = 0
		}
		d.releasePicture()
		d.view = "controls"
		return nil
	}
	if d.view == "controls" && (q.Op == "controlsFilter" || q.Op == "controlsSearch") {
		if q.Op == "controlsFilter" {
			switch q.Text {
			case "all", "fields", "actions", "links", "model", "history", "text":
			default:
				return errors.New("invalid")
			}
			d.controlMode = q.Text
			d.controlSearch = ""
		} else {
			if len([]rune(q.Text)) > 120 || strings.IndexFunc(q.Text, unicode.IsControl) >= 0 {
				return errors.New("invalid")
			}
			d.controlMode = ""
			d.controlSearch = strings.ToLower(strings.TrimSpace(q.Text))
		}
		d.selectedControl = ""
		d.controlPage = 0
		return nil
	}
	if q.Op != "picture" {
		d.releasePicture()
	}
	osAPI := d.g.native
	switch q.Op {
	case "home", "browser", "player":
		d.view = q.Op
		d.window = remoteTarget{}
		d.file = remoteFiles{}
		return nil
	case "files":
		if d.view != "files" {
			d.file = remoteFiles{}
		}
		d.file.dir = ""
		d.file.filter = ""
		d.file.page = 0
		d.view = "files"
		return nil
	}
	if mediaVerb(q.Op) {
		return osAPI.media(q.Op)
	}
	if d.view == "files" && q.ID == "" {
		return d.fileCommand(q, remoteTarget{})
	}
	if d.view == "browser" && q.ID == "" && q.Op == "newtab" {
		return d.tabCommand(q, remoteTarget{})
	}
	if d.view == "controls" && q.Op == "picture" {
		if !d.approve(scopePicture, "Показывать на телефоне только окно "+d.window.Name+" и разрешить касания? Видимое содержимое этого окна будет передано телефону.") {
			return errDenied
		}
		if err := osAPI.windows(d.window, "focus", ""); err != nil {
			return err
		}
		d.approved = true
		d.view = "picture"
		d.lastImage = [32]byte{}
		return nil
	}
	t, ok := d.live[q.ID]
	if !ok || t.Off || !slices.Contains(strings.Fields(t.Actions), q.Op) {
		return errStale
	}
	switch d.view {
	case "files":
		return d.fileCommand(q, t)
	case "browser":
		return d.tabCommand(q, t)
	case "controls":
		if t.Kind == "page" {
			switch q.Op {
			case "later":
				d.controlPage++
				return nil
			case "earlier":
				d.controlPage = max(0, d.controlPage-1)
				return nil
			}
			return errStale
		}
		editing := q.Op == "write" || q.Op == "insert"
		if editing && (t.Kind != "edit" || len([]rune(q.Text)) > 1024 || strings.IndexFunc(q.Text, unicode.IsControl) >= 0 || q.Op == "insert" && q.Text == "") {
			return errors.New("invalid")
		}
		ambiguous := strings.TrimSpace(t.Name) == "" || strings.EqualFold(t.Name, t.Kind)
		// Never silently actuate a destructive or unlabelled control by a
		// standing grant, regardless of UIA pattern (press/toggle/select/write).
		isChatSend := q.Op == "sendMessage" && chatSend(d.window, t)
		if q.Op == "sendMessage" && !isChatSend {
			return errStale
		}
		if d.g.id.trustedRemote() && !isChatSend && (dangerousRemote(t.Name) || ambiguous) {
			return errRemoteManual
		}
		if editing || dangerousRemote(t.Name) || q.Op == "press" && ambiguous {
			if !d.approve(scopeField, "Действие в окне «"+d.window.Name+"»\n"+q.Op+" · "+t.Name) {
				return errDenied
			}
			if e := osAPI.windows(d.window, "focus", ""); e != nil {
				return e
			}
		}
		if !d.alive() {
			return errDenied
		}
		if isChatSend {
			q.Op = "press"
		}
		e := osAPI.control(d.window, t, q.Op, q.Text)
		if e == nil && (d.controlMode == "model" || d.controlMode == "history" || d.controlMode == "fields" || d.selectedControl != "") {
			d.controlMode, d.controlSearch, d.selectedControl = "", "", ""
			d.controlPage = 0
		}
		return e
	case "home":
		switch q.Op {
		case "launch":
			if !d.approve(scopeLaunch, "Запустить ярлык или приложение?\n"+t.path) {
				return errDenied
			}
			f, e := os.Lstat(t.path)
			if e != nil || !f.Mode().IsRegular() || f.ModTime().UnixNano() != t.stamp || !osAPI.localPath(t.path) {
				return errStale
			}
			if d.g.id.trustedRemote() || t.Kind == "installed" {
				launcher, ok := osAPI.(interface{ trustedLaunch(remoteTarget) error })
				if !ok {
					return errRemoteManual
				}
				return launcher.trustedLaunch(t)
			}
			return osAPI.open(t.path)
		case "close":
			if !d.approve(scopeClose, "Закрыть окно?\n"+t.Name+" · "+t.Sub) {
				return errDenied
			}
			return osAPI.windows(t, "close", "")
		case "focus", "min", "max", "restore":
			return osAPI.windows(t, q.Op, "")
		case "inspect", "explore":
			if err := osAPI.windows(t, "focus", ""); err != nil {
				return err
			}
			if q.Op == "explore" {
				p := osAPI.folder(t)
				if p == "" {
					return errMissing
				}
				d.file = remoteFiles{}
				return d.allowFolder(p)
			}
			d.window = t
			d.controlMode, d.controlSearch, d.selectedControl = "", "", ""
			d.point = nil
			d.controlPage = 0
			d.view = "controls"
			return nil
		}
	}
	return errStale
}
func dangerousRemote(label string) bool {
	name := strings.ToLower(label)
	for _, s := range []string{"delete", "remove", "reset", "pay", "purchase", "buy", "submit", "send", "close", "erase", "install", "accept", "allow", "confirm", "save", "run", "execute", "exit", "format", "yes", "удал", "очист", "куп", "оплат", "подтвер", "сброс", "принять", "разреш", "закры", "установ", "отправ", "сохран", "выйти", "выход", "запуст", "выполн", "форматир", "применить"} {
		if strings.Contains(name, s) {
			return true
		}
	}
	return name == "ok" || strings.HasPrefix(name, "ok ") || name == "ок" || name == "да"
}
func fileSafeName(name string) bool {
	s := strings.ToLower(name)
	if name == "" || name != filepath.Base(name) || strings.HasPrefix(s, ".") || strings.ContainsAny(s, "/\\:*?\"<>|\x00") || strings.TrimRight(s, ". ") != s || !filepath.IsLocal(name) || cutRemote(name, 255) != name {
		return false
	}
	switch s {
	case "windows", "appdata", "program files", "program files (x86)", "programdata", "system volume information", "$recycle.bin", "boot", "efi", "recovery", "ntuser.dat", "credentials", "cookies", "login data", "local state", "secrets", "passwords", "pass", "sam", "security":
		return false
	}
	for _, str := range []string{"password", "парол", "secret", "wallet", "keystore", "id_rsa", "id_ed25519", "authenticator"} {
		if strings.Contains(s, str) {
			return false
		}
	}
	switch filepath.Ext(s) {
	case ".pfx", ".pem", ".p12", ".key", ".kdbx", ".kdb", ".jks", ".keystore", ".db", ".sqlite", ".env", ".rdp", ".lnk", ".url", ".bat", ".exe", ".reg", ".ps1", ".vbs", ".scr", ".cmd", ".com", ".msi", ".dll", ".sys", ".dat", ".ini", ".jar":
		return false
	}
	return true
}
