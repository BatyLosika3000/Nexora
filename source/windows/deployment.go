package main

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

//go:embed browser-extension/*.js browser-extension/manifest.json browser-extension/_locales/*/messages.json
var browserBundle embed.FS

const appBinary = "Nexora.exe"
const legacyAppBinary = "PhoneBridge.exe"
const radioBinary = "Nexora.Radio.dll"
const extensionDir = "extension"

var browserFiles = []string{"worker.js", "remote.js", "handoff.js", "card.js", "manifest.json", "_locales/ru/messages.json", "_locales/en/messages.json"}

// The extension path stays constant between releases and is independent of
// the download/extraction folder. Repair missing or outdated bundled files.
func ensureBrowserBundle(dest string) error {
	if !filepath.IsAbs(dest) {
		return fmt.Errorf("invalid extension directory")
	}
	for _, name := range browserFiles {
		b, err := browserBundle.ReadFile("browser-extension/" + name)
		if err != nil {
			return err
		}
		path := filepath.Join(dest, extensionDir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		if err := replaceFile(path, b); err != nil {
			return err
		}
	}
	return nil
}

// A native host manifest always targets the installed executable, not the
// versioned download or the unpacked extension directory.
func nativeHostManifest(exe string) ([]byte, error) {
	if !filepath.IsAbs(exe) || !strings.EqualFold(filepath.Base(exe), appBinary) {
		return nil, fmt.Errorf("invalid Nexora executable path")
	}
	return json.Marshal(map[string]any{"name": tabHost, "description": "Nexora", "type": "stdio", "path": exe, "allowed_origins": []string{tabOrigin}})
}

func startupCommand(exe string) string { return `"` + exe + `" --tray` }
func migrateStartup(current string, disabled bool, exe string) bool {
	return !disabled && strings.TrimSpace(current) != "" && !strings.EqualFold(current, startupCommand(exe))
}

func replaceFile(path string, data []byte) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return nil
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".phonebridge-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func installRelease(src, dest, dllHash string) error {
	return installAndStart(src, dest, dllHash, nil)
}
func installAndStart(src, dest, dllHash string, start func() error) error {
	dll, err := os.ReadFile(filepath.Join(filepath.Dir(src), radioBinary))
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(dll)) != dllHash {
		return fmt.Errorf("%s", localText("Проверка Nexora.Radio.dll не пройдена. Распакуй EXE и DLL из одного архива."))
	}
	exe, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if len(exe) == 0 {
		return fmt.Errorf("%s", localText("Пустой EXE"))
	}
	type part struct {
		path      string
		data, old []byte
		existed   bool
	}
	parts := []part{{path: filepath.Join(dest, radioBinary), data: dll}}
	for _, name := range browserFiles {
		b, err := browserBundle.ReadFile("browser-extension/" + name)
		if err != nil {
			return err
		}
		parts = append(parts, part{path: filepath.Join(dest, extensionDir, name), data: b})
	}
	parts = append(parts, part{path: filepath.Join(dest, appBinary), data: exe})
	// Update the old installed executable only when present, preserving existing
	// shortcuts and registry commands. It forwards to Nexora.exe.
	legacy := filepath.Join(dest, legacyAppBinary)
	if _, legacyErr := os.Stat(legacy); legacyErr == nil {
		parts = append(parts, part{path: legacy, data: exe})
	} else if !os.IsNotExist(legacyErr) {
		return legacyErr
	}
	if err = os.MkdirAll(filepath.Join(dest, extensionDir), 0700); err != nil {
		return err
	}
	for i := range parts {
		a := &parts[i]
		if err = os.MkdirAll(filepath.Dir(a.path), 0700); err != nil {
			return err
		}
		a.old, err = os.ReadFile(a.path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		a.existed = err == nil
	}
	for i, a := range parts {
		err = replaceFile(a.path, a.data)
		last := i - 1
		if err == nil && i == len(parts)-1 && start != nil {
			last = i
			err = start()
		}
		if err != nil {
			for j := last; j >= 0; j-- {
				prev := parts[j]
				var undo error
				if prev.existed {
					undo = replaceFile(prev.path, prev.old)
				} else {
					undo = os.Remove(prev.path)
				}
				if undo != nil {
					return fmt.Errorf(localText("%w. Ошибка восстановления %v"), err, undo)
				}
			}
			return err
		}
	}
	return nil
}
