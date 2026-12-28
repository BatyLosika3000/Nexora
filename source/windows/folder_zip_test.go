package main

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func putTestFile(t *testing.T, name string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}
}
func TestFolderZIPRoundTrip(t *testing.T) {
	base := t.TempDir()
	source := filepath.Join(base, "Фото и документы")
	temp := t.TempDir()
	content := map[string][]byte{
		"Фото и документы/Текст.txt":             bytes.Repeat([]byte("Hello, мир\n"), 500),
		"Фото и документы/Изображения/photo.jpg": {0xff, 0xd8, 1, 2, 3, 0xff, 0xd9},
		"Фото и документы/.hidden":               []byte("selected folder entry"),
		"Фото и документы/Пустой.txt":            {},
	}
	for name, data := range content {
		putTestFile(t, filepath.Join(base, filepath.FromSlash(name)), data)
	}
	if err := os.MkdirAll(filepath.Join(source, "Пустая папка"), 0700); err != nil {
		t.Fatal(err)
	}
	archive, cleanup, err := archiveFolder(context.Background(), source, temp, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	if filepath.Base(archive) != "Фото и документы.zip" {
		t.Fatal(archive)
	}
	r, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	dirs := map[string]bool{}
	files := map[string]bool{}
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			dirs[f.Name] = true
			continue
		}
		want, ok := content[f.Name]
		if !ok {
			t.Fatalf("unexpected file %s", f.Name)
		}
		reader, e := f.Open()
		if e != nil {
			t.Fatal(e)
		}
		data, e := io.ReadAll(reader)
		reader.Close()
		if e != nil || !bytes.Equal(data, want) {
			t.Fatalf("corrupt %s: %v", f.Name, e)
		}
		if f.Name == "Фото и документы/Изображения/photo.jpg" && f.Method != zip.Store {
			t.Fatal("compressed-media file was recompressed")
		}
		files[f.Name] = true
	}
	r.Close()
	for name := range content {
		if !files[name] {
			t.Fatal("missing", name)
		}
	}
	for _, name := range []string{"Фото и документы/", "Фото и документы/Изображения/", "Фото и документы/Пустая папка/"} {
		if !dirs[name] {
			t.Fatal("missing dir", name)
		}
	}
	if len(files) != len(content) {
		t.Fatal("unexpected file count")
	}
	cleanup()
	if _, err = os.Stat(archive); !os.IsNotExist(err) {
		t.Fatal("temp archive was not deleted", err)
	}
	for name, want := range content {
		got, e := os.ReadFile(filepath.Join(base, filepath.FromSlash(name)))
		if e != nil || !bytes.Equal(got, want) {
			t.Fatal("source changed", name)
		}
	}
}

func TestFolderZIPCancellationAndSourceMutationCleanUp(t *testing.T) {
	base := t.TempDir()
	source := filepath.Join(base, "folder")
	file := filepath.Join(source, "data.txt")
	putTestFile(t, file, bytes.Repeat([]byte("data"), 1000))
	temp := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, _, err := archiveFolder(ctx, source, temp, func(msg string) {
		if msg == "Архивация… 0%" {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal("cancel", err)
	}
	assertEmpty := func() {
		entries, e := os.ReadDir(temp)
		if e != nil || len(entries) != 0 {
			t.Fatal("partial ZIP leaked", entries, e)
		}
	}
	assertEmpty()
	_, _, err = archiveFolder(context.Background(), source, temp, func(msg string) {
		if msg == "Архивация… 0%" {
			putTestFile(t, file, []byte("changed"))
		}
	})
	if err == nil {
		t.Fatal("source mutation was not detected")
	}
	assertEmpty()
}

func TestFolderZIPRejectsLinkOutside(t *testing.T) {
	base := t.TempDir()
	source := filepath.Join(base, "folder")
	temp := t.TempDir()
	putTestFile(t, filepath.Join(source, "chosen.txt"), []byte("chosen"))
	outside := filepath.Join(base, "private.txt")
	putTestFile(t, outside, []byte("outside"))
	if e := os.Symlink(outside, filepath.Join(source, "link")); e != nil {
		t.Skip("symlink permission unavailable:", e)
	}
	if _, _, e := archiveFolder(context.Background(), source, temp, nil); e == nil {
		t.Fatal("link must not be followed")
	}
	if entries, e := os.ReadDir(temp); e != nil || len(entries) != 0 {
		t.Fatal("temp archive left", e)
	}
}

func TestFolderZIPTempInsideSelection(t *testing.T) {
	source := filepath.Join(t.TempDir(), "folder")
	temp := filepath.Join(source, "tmp")
	if err := os.MkdirAll(temp, 0700); err != nil {
		t.Fatal(err)
	}
	putTestFile(t, filepath.Join(source, "only.txt"), []byte("one"))
	archive, cleanup, err := archiveFolder(context.Background(), source, temp, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	r, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for _, f := range r.File {
		if strings.Contains(f.Name, "pb-folder-") {
			t.Fatal("archive included itself")
		}
	}
	if len(r.File) != 3 {
		t.Fatal("unexpected contents", len(r.File))
	}
}

func TestFolderZIPNameAndProgress(t *testing.T) {
	name := folderZIPName(strings.Repeat("я", 200))
	if len(name) > 244 || !strings.HasSuffix(name, ".zip") || len([]rune(name)) > 150 {
		t.Fatal(name)
	}
	if safeArchiveName("../escape") || safeArchiveName("C:/escape") || safeArchiveName("folder\\escape") {
		t.Fatal("unsafe name accepted")
	}
	if percent, detail := zoneProgress("Архивация… 57%"); percent != 57 || detail != "Создаю ZIP" {
		t.Fatal(percent, detail)
	}
}
