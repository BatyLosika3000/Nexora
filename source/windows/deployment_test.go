package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestReleaseMoveAndUpdate(t *testing.T) {
	base := t.TempDir()
	dest := filepath.Join(base, "Programs", "PhoneBridge")
	dir := filepath.Join(base, "Загрузки 1")
	src := filepath.Join(dir, "PhoneBridge-1.exe")
	dll := []byte("radio")
	hash := fmt.Sprintf("%x", sha256.Sum256(dll))
	put := func(path, value string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(path, want string) {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil || string(b) != want {
			t.Fatal(path, err)
		}
	}
	put(src, "v1")
	put(filepath.Join(dir, radioBinary), string(dll))
	settings := filepath.Join(base, "PhoneBridge", "panel-appearance.json")
	pairing := filepath.Join(base, "PhoneBridge", "bluetooth.bin")
	put(settings, "mysettings")
	put(pairing, "pair")
	if err := installRelease(src, dest, hash); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir, dir+" moved"); err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(dest, appBinary)
	check(app, "v1")
	next := filepath.Join(base, "other", "v2.exe")
	put(next, "v2")
	put(filepath.Join(filepath.Dir(next), radioBinary), "mismatch")
	if installRelease(next, dest, hash) == nil {
		t.Fatal("mismatched DLL")
	}
	check(app, "v1")
	put(filepath.Join(filepath.Dir(next), radioBinary), string(dll))
	for i := 0; i < 2; i++ {
		if err := installRelease(next, dest, hash); err != nil {
			t.Fatal(err)
		}
	}
	check(app, "v2")
	check(settings, "mysettings")
	check(pairing, "pair")
	for _, name := range []string{"manifest.json", "card.js", "handoff.js", "remote.js", "worker.js", "_locales/ru/messages.json", "_locales/en/messages.json"} {
		data, err := browserBundle.ReadFile("browser-extension/" + name)
		if err != nil {
			t.Fatal(err)
		}
		check(filepath.Join(dest, extensionDir, name), string(data))
	}
	if !migrateStartup(startupCommand(src), false, app) || migrateStartup("", false, app) || migrateStartup(startupCommand(src), true, app) || migrateStartup(startupCommand(app), false, app) {
		t.Fatal("startup policy")
	}
}
func TestBrowserOriginMatchesKey(t *testing.T) {
	var m struct{ Key string }
	b, _ := browserBundle.ReadFile("browser-extension/manifest.json")
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	key, err := base64.StdEncoding.DecodeString(m.Key)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(key)
	id := ""
	for _, v := range digest[:16] {
		id += string([]byte{'a' + v/16, 'a' + v%16})
	}
	if "chrome-extension://"+id+"/" != tabOrigin {
		t.Fatal(id)
	}
}

func TestNexoraRenamePreservesLegacyShortcut(t *testing.T) {
	base := t.TempDir()
	dest := filepath.Join(base, "Programs", "PhoneBridge")
	if err := os.MkdirAll(dest, 0700); err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(dest, legacyAppBinary)
	src := filepath.Join(base, "Nexora-1.1.18.exe")
	dll := []byte("radio")
	for path, data := range map[string][]byte{legacy: []byte("old"), src: []byte("new"), filepath.Join(base, radioBinary): dll} {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := installRelease(src, dest, fmt.Sprintf("%x", sha256.Sum256(dll))); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{appBinary, legacyAppBinary} {
		b, err := os.ReadFile(filepath.Join(dest, name))
		if err != nil || string(b) != "new" {
			t.Fatal(name, err)
		}
	}
	if !migrateStartup(startupCommand(legacy), false, filepath.Join(dest, appBinary)) {
		t.Fatal("old startup path not migrated")
	}
	if migrateStartup(startupCommand(legacy), true, filepath.Join(dest, appBinary)) {
		t.Fatal("disabled startup changed")
	}
}

func TestBrowserBundleRepairAndStableHost(t *testing.T) {
	dest := filepath.Join(t.TempDir(), "Программы с пробелами", "PhoneBridge")
	if err := ensureBrowserBundle(dest); err != nil {
		t.Fatal(err)
	}
	for _, name := range browserFiles {
		path := filepath.Join(dest, extensionDir, name)
		if err := os.WriteFile(path, []byte("stale"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(filepath.Join(dest, extensionDir, "manifest.json")); err != nil {
		t.Fatal(err)
	}
	if err := ensureBrowserBundle(dest); err != nil {
		t.Fatal(err)
	}
	for _, name := range browserFiles {
		got, err := os.ReadFile(filepath.Join(dest, extensionDir, name))
		want, _ := browserBundle.ReadFile("browser-extension/" + name)
		if err != nil || string(got) != string(want) {
			t.Fatalf("repair %s: %v", name, err)
		}
	}
	// Idempotent repairs preserve files which are already up to date.
	path := filepath.Join(dest, extensionDir, "manifest.json")
	before, _ := os.Stat(path)
	if err := ensureBrowserBundle(dest); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(path)
	if !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("unneeded rewrite")
	}
	exe := filepath.Join(dest, appBinary)
	data, err := nativeHostManifest(exe)
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Name, Path, Type string
		Allowed          []string `json:"allowed_origins"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Name != tabHost || manifest.Path != exe || manifest.Type != "stdio" || len(manifest.Allowed) != 1 || manifest.Allowed[0] != tabOrigin {
		t.Fatal("bad host manifest")
	}
	for _, bad := range []string{"Nexora.exe", filepath.Join(dest, "Nexora-1.1.24.exe"), filepath.Join(dest, "extension", "worker.js")} {
		if _, err := nativeHostManifest(bad); err == nil {
			t.Fatal("accepted wrong path", bad)
		}
	}
}
