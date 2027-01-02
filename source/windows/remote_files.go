package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type remoteFiles struct {
	root, dir, filter, sort string
	page                    int
	picked                  *remoteTarget
	move                    bool
}

func (d *remoteDesk) permitted(p string) bool {
	if p == "" || !d.g.native.localPath(p) {
		return false
	}
	if guard, ok := d.g.native.(interface{ visibleFile(string) bool }); ok && !guard.visibleFile(p) {
		return false
	}
	for _, part := range strings.FieldsFunc(p[len(filepath.VolumeName(p)):], func(r rune) bool { return r == '/' || r == '\\' }) {
		if !fileSafeName(part) {
			return false
		}
	}
	return true
}
func (d *remoteDesk) inside(p string) bool {
	if d.file.root == "" || !d.permitted(p) {
		return false
	}
	rel, e := filepath.Rel(d.file.root, p)
	return e == nil && filepath.IsLocal(rel)
}
func (d *remoteDesk) allowFolder(p string) error {
	p = filepath.Clean(p)
	if !d.trustedFolder(p) {
		return errRemoteManual
	}
	if !d.permitted(p) || !d.approve(scopeFolder, "Разрешить просмотр папки и её вложенных папок?\n"+p+"\nСкачивание и изменения потребуют дополнительного подтверждения.") {
		return errDenied
	}
	if !d.permitted(p) {
		return errStale
	}
	d.file.root = p
	d.file.dir = p
	d.file.filter = ""
	d.file.page = 0
	d.view = "files"
	return nil
}
func remoteInfo(fi os.FileInfo) string {
	when := fi.ModTime().Format("02.01.2006 15:04")
	if fi.IsDir() {
		return when
	}
	return fmt.Sprintf("%d B  ·  %s", fi.Size(), when)
}
func (d *remoteDesk) fileRows() ([]remoteTarget, error) {
	f := &d.file
	var rows []remoteTarget
	if f.dir == "" {
		d.title = ""
		for _, p := range d.g.native.roots() {
			if d.permitted(p) && d.trustedFolder(p) {
				label := filepath.Base(p)
				if filepath.Dir(p) == p {
					label = p
				}
				rows = append(rows, remoteTarget{path: p, remoteRow: remoteRow{ID: remoteID("root", p), Name: label, Sub: p, Kind: "root", Actions: "enter"}})
			}
		}
		return rows, nil
	}
	if !d.inside(f.dir) {
		return nil, errDenied
	}
	d.title = f.dir
	if f.picked != nil {
		d.status = "⧉ " + f.picked.Name
	}
	folder, e := os.Open(f.dir)
	if e != nil {
		return nil, errMissing
	}
	defer folder.Close()
	type entry struct {
		info os.FileInfo
		path string
	}
	var all []entry
	many := false
	for count := 0; count < 20000; {
		items, err := folder.ReadDir(min(256, 20000-count))
		count += len(items)
		for _, it := range items {
			if !fileSafeName(it.Name()) || it.Type()&os.ModeSymlink != 0 || !strings.Contains(strings.ToLower(it.Name()), f.filter) {
				continue
			}
			info, e := it.Info()
			if e != nil || !info.IsDir() && !info.Mode().IsRegular() {
				continue
			}
			all = append(all, entry{info, filepath.Join(f.dir, it.Name())})
		}
		if err != nil {
			if err != io.EOF {
				return nil, errMissing
			}
			break
		}
		if count >= 20000 {
			many = true
		}
		if d.ctx.Err() != nil {
			return nil, errDenied
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i].info, all[j].info
		switch {
		case a.IsDir() != b.IsDir():
			return a.IsDir()
		case f.sort == "size" && a.Size() != b.Size():
			return a.Size() > b.Size()
		case f.sort == "date" && !a.ModTime().Equal(b.ModTime()):
			return a.ModTime().After(b.ModTime())
		}
		return strings.ToLower(a.Name()) < strings.ToLower(b.Name())
	})
	const block = 60
	f.page = min(f.page, max(0, (len(all)-1)/block))
	if f.page > 0 {
		rows = append(rows, remoteTarget{remoteRow: remoteRow{ID: "back", Kind: "page", Name: "‹", Actions: "earlier"}})
	}
	for _, a := range all[f.page*block : min((f.page+1)*block, len(all))] {
		if !d.inside(a.path) {
			continue
		}
		kind, actions := "file", "info download copy move rename"
		if a.info.IsDir() {
			kind, actions = "dir", "enter info show"
		} else if launchDocument(a.path) {
			actions += " show"
		}
		stamp := a.info.ModTime().UnixNano()
		id := remoteID(a.path, fmt.Sprint(stamp), fmt.Sprint(a.info.Size()))
		rows = append(rows, remoteTarget{path: a.path, stamp: stamp, remoteRow: remoteRow{ID: id, Kind: kind, Name: a.info.Name(), Sub: remoteInfo(a.info), Actions: actions}})
	}
	if len(all) > (f.page+1)*block {
		rows = append(rows, remoteTarget{remoteRow: remoteRow{ID: "nextPage", Name: "›", Kind: "page", Actions: "later"}})
	}
	if many {
		d.status = "20 000 · лимит просмотра папки"
	}
	return rows, nil
}
func launchDocument(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".jpg", ".jpeg", ".png", ".mp3", ".mp4", ".mkv", ".pdf", ".txt", ".docx", ".xlsx", ".pptx", ".wav", ".webp", ".gif":
		return true
	}
	return false
}
func remoteFileCurrent(sys remoteNative, t remoteTarget) bool {
	if !sys.localPath(t.path) {
		return false
	}
	info, e := os.Lstat(t.path)
	return e == nil && info.ModTime().UnixNano() == t.stamp && (t.Kind == "dir" && info.IsDir() || t.Kind == "file" && info.Mode().IsRegular())
}
func (d *remoteDesk) fileCommand(q remoteRequest, t remoteTarget) error {
	f := &d.file
	sys := d.g.native
	if q.Op == "enter" && t.Kind == "root" {
		return d.allowFolder(t.path)
	}
	if !d.inside(f.dir) {
		return errStale
	}
	switch q.Op {
	case "parent":
		if f.dir == f.root {
			f.dir = ""
		} else {
			f.dir = filepath.Dir(f.dir)
		}
		f.page = 0
		f.filter = ""
		return nil
	case "filter":
		f.filter = strings.ToLower(cutRemote(q.Text, 80))
		f.page = 0
		return nil
	case "sort":
		if q.Text != "name" && q.Text != "size" && q.Text != "date" {
			return errStale
		}
		f.sort = q.Text
		f.page = 0
		return nil
	case "earlier":
		f.page = max(0, f.page-1)
		return nil
	case "later":
		f.page++
		return nil
	case "reveal":
		if !d.approve(scopeReveal, "Открыть в Проводнике?\n"+f.dir) {
			return errDenied
		}
		return sys.open(f.dir)
	case "mkdir":
		if !fileSafeName(q.Text) {
			return errors.New("invalid")
		}
		path := filepath.Join(f.dir, q.Text)
		if !d.approve(scopeCreate, "Создать папку?\n"+path) || !d.inside(f.dir) {
			return errDenied
		}
		if os.Mkdir(path, 0700) != nil {
			return errors.New("exists")
		}
		return nil
	case "paste":
		if f.picked == nil {
			return errStale
		}
		e := d.filePaste(*f.picked, filepath.Base(f.picked.path), f.move)
		if e == nil {
			f.picked = nil
		}
		return e
	}
	if !d.inside(t.path) || !remoteFileCurrent(sys, t) {
		return errStale
	}
	switch q.Op {
	case "enter":
		f.dir = t.path
		f.page = 0
		f.filter = ""
	case "show":
		if !d.approve(scopeShow, "Открыть на этом ПК?\n"+t.path) || !remoteFileCurrent(sys, t) {
			return errDenied
		}
		return sys.open(t.path)
	case "info":
		return nil
	case "copy", "move":
		f.picked = &t
		f.move = q.Op == "move"
	case "rename":
		if !fileSafeName(q.Text) || !strings.EqualFold(filepath.Ext(q.Text), filepath.Ext(t.Name)) {
			return errors.New("invalid")
		}
		return d.filePaste(t, q.Text, true)
	case "download":
		if !d.approve(scopeDownload, "Передать файл на сопряжённый телефон?\n"+t.path) || !remoteFileCurrent(sys, t) {
			return errDenied
		}
		return d.fileTask(func(ctx context.Context, progress func(string)) error { return sys.send(ctx, t.path, progress) })
	default:
		return errStale
	}
	return nil
}
func (d *remoteDesk) fileTask(work func(context.Context, func(string)) error) error {
	g := d.g
	if !g.sending.CompareAndSwap(false, true) {
		return errors.New("busy")
	}
	report := func(msg string) { g.report.Store(cutRemote(msg, 120)); g.signal() }
	report("…")
	go func() {
		defer g.sending.Store(false)
		if err := work(g.ctx, report); err != nil {
			report("⚠ Операция не завершена")
		} else {
			report("✓ Готово")
		}
		time.AfterFunc(5*time.Second, func() {
			if !g.sending.Load() {
				report("")
			}
		})
	}()
	return nil
}
func (d *remoteDesk) filePaste(t remoteTarget, name string, move bool) error {
	dst := filepath.Join(d.file.dir, name)
	sys := d.g.native
	if !fileSafeName(name) || !remoteFileCurrent(sys, t) {
		return errStale
	}
	if _, e := os.Lstat(dst); !os.IsNotExist(e) {
		return errors.New("exists")
	}
	action := "Копировать"
	if move {
		action = "Переместить"
	}
	if !d.approve(scopeFileChange, action+" файл?\n"+t.path+"\n→ "+dst) || !remoteFileCurrent(sys, t) || !d.inside(d.file.dir) {
		return errDenied
	}
	return d.fileTask(func(ctx context.Context, _ func(string)) error {
		return copyRemoteFile(ctx, t.path, dst, move, sys.localPath)
	})
}

// Exclusive output creation and a recheck protect existing files and ensure
// that cancellation or a changed source never removes the original.
func copyRemoteFile(ctx context.Context, src, dst string, move bool, allowed func(string) bool) error {
	if ctx.Err() != nil || !allowed(src) || !allowed(filepath.Dir(dst)) {
		return errDenied
	}
	in, e := os.Open(src)
	if e != nil {
		return e
	}
	defer in.Close()
	before, e := in.Stat()
	if e != nil || !before.Mode().IsRegular() {
		return errStale
	}
	out, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	created, _ := out.Stat()
	complete := false
	defer func() {
		out.Close()
		if !complete {
			if now, e := os.Lstat(dst); e == nil && os.SameFile(created, now) {
				os.Remove(dst)
			}
		}
	}()
	buf := make([]byte, 128<<10)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n, e := in.Read(buf)
		if n > 0 {
			if _, we := out.Write(buf[:n]); we != nil {
				return we
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
	}
	if e = out.Sync(); e != nil {
		return e
	}
	if e = out.Close(); e != nil {
		return e
	}
	check, e := os.Lstat(src)
	if e != nil || !os.SameFile(check, before) || !check.ModTime().Equal(before.ModTime()) || check.Size() != before.Size() {
		return errStale
	}
	result, e := os.Lstat(dst)
	if e != nil || !os.SameFile(created, result) || result.Size() != before.Size() || ctx.Err() != nil || !allowed(dst) {
		return errStale
	}
	complete = true
	if move {
		in.Close()
		if !allowed(src) || ctx.Err() != nil {
			return errDenied
		}
		return os.Remove(src)
	}
	return nil
}
