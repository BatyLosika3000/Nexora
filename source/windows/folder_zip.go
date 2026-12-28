package main

import (
	"archive/zip"
	"compress/flate"
	"context"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

type folderEntry struct {
	rel  string
	info fs.FileInfo
}

// The outgoing filename must retain .zip even after fileName's existing
// length limit and fit Android's usual 255-byte filename limit.
func folderZIPName(folder string) string {
	stem := uploadName(filepath.Base(filepath.Clean(folder)))
	r := []rune(stem)
	if len(r) > 146 {
		r = r[:146]
	}
	for len(string(r)) > 240 {
		r = r[:len(r)-1]
	}
	stem = strings.TrimRight(string(r), " .")
	if stem == "" {
		stem = "Folder"
	}
	return stem + ".zip"
}

func safeArchiveName(name string) bool {
	if name == "." || !fs.ValidPath(name) || strings.ContainsAny(name, "\\:") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || part == "." || part == ".." || strings.IndexFunc(part, unicode.IsControl) >= 0 {
			return false
		}
	}
	return true
}

func ordinaryArchiveEntry(info fs.FileInfo) bool {
	return info.Mode()&fs.ModeSymlink == 0 && !archiveReparsePoint(info) && (info.IsDir() || info.Mode().IsRegular())
}

// Already-compressed media, packages and archives are stored verbatim.
// Other files use fast DEFLATE, keeping CPU use low for a local transfer.
func folderCompression(name string) uint16 {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".zip", ".7z", ".rar", ".gz", ".xz", ".bz2", ".zst", ".apk", ".jar", ".docx", ".xlsx", ".pptx", ".pdf",
		".jpg", ".jpeg", ".png", ".webp", ".gif", ".heic", ".avif", ".mp4", ".mkv", ".mov", ".webm",
		".mp3", ".aac", ".m4a", ".ogg", ".opus", ".flac", ".iso":
		return zip.Store
	}
	return zip.Deflate
}

type folderProgress struct {
	ctx         context.Context
	total, done int64
	last        time.Time
	report      func(string)
}

func (p *folderProgress) add(n int64) {
	p.done += n
	now := time.Now()
	if now.Sub(p.last) >= 250*time.Millisecond {
		p.last = now
		p.report(fmt.Sprintf(localText("Архивация… %d%%"), min(99, filePercent(p.done, p.total))))
	}
}

type folderReader struct {
	source   io.Reader
	progress *folderProgress
}

func (r folderReader) Read(b []byte) (int, error) {
	if err := r.progress.ctx.Err(); err != nil {
		return 0, err
	}
	n, e := r.source.Read(b)
	if n > 0 {
		r.progress.add(int64(n))
	}
	return n, e
}

// Read only within the explicitly selected folder, including its empty
// subdirectories. Reject symlinks, junctions, offline/reparse files and device
// entries rather than silently following them or sending an incomplete ZIP.
// The private temporary directory is created AFTER recording the tree, so a
// selected ancestor of TEMP cannot accidentally include the generated archive.
func archiveFolder(ctx context.Context, selected, tempBase string, report func(string)) (archive string, cleanup func(), err error) {
	if report == nil {
		report = func(string) {}
	}
	if err = ctx.Err(); err != nil {
		return "", nil, err
	}
	source, err := filepath.Abs(selected)
	if err != nil {
		return "", nil, err
	}
	if filepath.Dir(source) == source {
		return "", nil, fmt.Errorf("%s", localText("Выбери папку, а не весь диск"))
	}
	name := filepath.Base(source)
	if !safeArchiveName(name) || strings.Contains(name, "/") {
		return "", nil, fmt.Errorf("%s", localText("Небезопасное имя папки"))
	}
	top, err := os.Lstat(source)
	if err != nil {
		return "", nil, err
	}
	if !top.IsDir() || !ordinaryArchiveEntry(top) {
		return "", nil, fmt.Errorf("%s", localText("Выбери обычную папку, а не ссылку"))
	}
	root, err := os.OpenRoot(source)
	if err != nil {
		return "", nil, err
	}
	defer root.Close()
	opened, err := root.Stat(".")
	if err != nil || !ordinaryArchiveEntry(opened) || !opened.IsDir() || !os.SameFile(top, opened) {
		return "", nil, fmt.Errorf("%s", localText("Папка изменилась во время открытия"))
	}

	report(localText("Сканирую папку…"))
	entries := make([]folderEntry, 0, 64)
	var total int64
	err = fs.WalkDir(root.FS(), ".", func(rel string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if rel != "." && !safeArchiveName(rel) {
			return fmt.Errorf(localText("Небезопасное имя внутри папки: %s"), rel)
		}
		info, e := root.Lstat(filepath.FromSlash(rel))
		if e != nil {
			return e
		}
		if !ordinaryArchiveEntry(info) {
			return fmt.Errorf(localText("Папка содержит ссылку, специальный или облачный файл: %s"), rel)
		}
		if d.IsDir() != info.IsDir() {
			return fmt.Errorf(localText("Папка изменилась: %s"), rel)
		}
		if !info.IsDir() {
			if info.Size() < 0 || info.Size() > math.MaxInt64-total {
				return fmt.Errorf("%s", localText("Слишком большой объём папки"))
			}
			total += info.Size()
		}
		entries = append(entries, folderEntry{rel, info})
		return nil
	})
	if err != nil {
		return "", nil, fmt.Errorf(localText("Не удалось подготовить папку: %w"), err)
	}
	if err = ctx.Err(); err != nil {
		return "", nil, err
	}
	dir, err := os.MkdirTemp(tempBase, "pb-folder-")
	if err != nil {
		return "", nil, fmt.Errorf(localText("Не удалось создать временную папку: %w"), err)
	}
	remove := func() { _ = os.RemoveAll(dir) }
	ok := false
	defer func() {
		if !ok {
			remove()
		}
	}()
	target := filepath.Join(dir, folderZIPName(source))
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", nil, err
	}
	defer out.Close()
	writer := zip.NewWriter(out)
	writer.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) { return flate.NewWriter(w, flate.BestSpeed) })
	// Close a partial ZIP on error before removing it, but never send it.
	defer writer.Close()
	progress := &folderProgress{ctx: ctx, total: total, last: time.Now(), report: report}
	report(localText("Архивация… 0%"))
	buffer := make([]byte, 256<<10)
	for _, entry := range entries {
		if err = ctx.Err(); err != nil {
			return "", nil, err
		}
		current, e := root.Lstat(filepath.FromSlash(entry.rel))
		if e != nil || !ordinaryArchiveEntry(current) || !os.SameFile(entry.info, current) || current.IsDir() != entry.info.IsDir() {
			return "", nil, fmt.Errorf(localText("Содержимое папки изменилось: %s"), entry.rel)
		}
		h, e := zip.FileInfoHeader(entry.info)
		if e != nil {
			return "", nil, e
		}
		h.Name = name
		if entry.rel != "." {
			h.Name += "/" + entry.rel
		}
		if current.IsDir() {
			h.Name += "/"
			h.Method = zip.Store
			if _, e = writer.CreateHeader(h); e != nil {
				return "", nil, e
			}
			continue
		}
		h.Method = folderCompression(entry.rel)
		e = func() error {
			f, e := root.Open(filepath.FromSlash(entry.rel))
			if e != nil {
				return e
			}
			defer f.Close()
			before, e := f.Stat()
			if e != nil || !ordinaryArchiveEntry(before) || !before.Mode().IsRegular() || !os.SameFile(entry.info, before) || before.Size() != entry.info.Size() || !before.ModTime().Equal(entry.info.ModTime()) {
				return fmt.Errorf(localText("Файл изменился во время подготовки: %s"), entry.rel)
			}
			dst, e := writer.CreateHeader(h)
			if e != nil {
				return e
			}
			// Copy only the original size plus one byte (if possible) to detect
			// concurrent appends without reading an indefinitely growing file.
			limit := before.Size()
			if limit < math.MaxInt64 {
				limit++
			}
			n, e := io.CopyBuffer(dst, folderReader{io.LimitReader(f, limit), progress}, buffer)
			if e != nil {
				return e
			}
			after, e := f.Stat()
			if e != nil || n != before.Size() || after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
				return fmt.Errorf(localText("Файл изменился при архивации: %s"), entry.rel)
			}
			return nil
		}()
		if e != nil {
			return "", nil, fmt.Errorf(localText("Не удалось создать ZIP: %w"), e)
		}
	}
	if err = ctx.Err(); err != nil {
		return "", nil, err
	}
	if err = writer.Close(); err != nil {
		return "", nil, fmt.Errorf(localText("Не удалось завершить ZIP (проверь свободное место): %w"), err)
	}
	if err = out.Close(); err != nil {
		return "", nil, err
	}
	if err = ctx.Err(); err != nil {
		return "", nil, err
	}
	ok = true
	report(localText("Архив готов · ") + filepath.Base(target))
	return target, remove, nil
}

// Preserve the existing file transfer path and protocol. A folder becomes
// exactly one temporary ordinary ZIP, which is deleted by the caller.
func prepareTransferPath(ctx context.Context, item string, report func(string)) (string, func(), error) {
	info, err := os.Lstat(item)
	if err != nil {
		return "", nil, err
	}
	if info.IsDir() {
		return archiveFolder(ctx, item, "", report)
	}
	return item, func() {}, nil
}
