package main

import (
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
)

type transfer struct {
	ID, Name string
	Size     int64
}
type fileBox struct {
	mu                 sync.Mutex
	dir, token         string
	outgoing, incoming []transfer
	busy               bool
	closed             bool
}

func newFileBox(token string) (*fileBox, error) {
	p, e := os.MkdirTemp("", "phonebridge-")
	if e != nil {
		return nil, e
	}
	return &fileBox{dir: p, token: token}, nil
}
func (b *fileBox) close() { b.mu.Lock(); b.closed = true; b.mu.Unlock(); os.RemoveAll(b.dir) }
func fileName(v string) string {
	v = strings.ReplaceAll(v, "\\", "/")
	v = filepath.Base(v)
	v = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(":*?<>|\"", r) {
			return '_'
		}
		return r
	}, v)
	v = strings.Trim(v, " .")
	if v == "" || v == "." || v == ".." {
		v = "file"
	}
	r := []rune(v)
	if len(r) > 150 {
		v = string(r[:150])
	}
	return v
}
func (b *fileBox) add(w http.ResponseWriter, r *http.Request, in bool) {
	name := fileName(r.URL.Query().Get("name"))
	b.mu.Lock()
	if b.closed || b.busy || len(b.incoming)+len(b.outgoing) >= 10 {
		b.mu.Unlock()
		http.Error(w, localText("Очередь заполнена"), 429)
		return
	}
	b.busy = true
	b.mu.Unlock()
	defer func() { b.mu.Lock(); b.busy = false; b.mu.Unlock() }()
	id := secret(16)
	path := filepath.Join(b.dir, id)
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		w.WriteHeader(500)
		return
	}
	n, e := io.Copy(f, r.Body)
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		os.Remove(path)
		http.Error(w, localText("Не удалось сохранить файл. Проверь свободное место"), 507)
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		os.Remove(path)
		w.WriteHeader(410)
		return
	}
	x := transfer{id, name, n}
	if in {
		b.incoming = append(b.incoming, x)
	} else {
		b.outgoing = append(b.outgoing, x)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(x)
}
func (b *fileBox) serve(w http.ResponseWriter, x transfer, attach bool) {
	f, e := os.Open(filepath.Join(b.dir, x.ID))
	if e != nil {
		w.WriteHeader(404)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", fmt.Sprint(x.Size))
	if attach {
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": x.Name}))
	}
	w.Header().Set("X-File-ID", x.ID)
	w.Header().Set("X-File-Name", base64.RawURLEncoding.EncodeToString([]byte(x.Name)))
	io.Copy(w, f)
}
func (b *fileBox) phone(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+b.token)) != 1 {
		w.WriteHeader(403)
		return
	}
	switch {
	case r.URL.Path == "/receive" && r.Method == "GET":
		b.mu.Lock()
		var x transfer
		if len(b.outgoing) > 0 {
			x = b.outgoing[0]
		}
		b.mu.Unlock()
		if x.ID == "" {
			w.WriteHeader(204)
			return
		}
		b.serve(w, x, false)
	case r.URL.Path == "/ack" && r.Method == "POST":
		b.mu.Lock()
		defer b.mu.Unlock()
		if len(b.outgoing) > 0 && b.outgoing[0].ID == r.URL.Query().Get("id") {
			os.Remove(filepath.Join(b.dir, b.outgoing[0].ID))
			b.outgoing = b.outgoing[1:]
		}
		w.WriteHeader(204)
	case r.URL.Path == "/send" && r.Method == "POST":
		b.add(w, r, true)
	default:
		http.NotFound(w, r)
	}
}
func (b *fileBox) browser(w http.ResponseWriter, r *http.Request, path string) bool {
	switch {
	case path == "upload" && r.Method == "POST":
		b.add(w, r, false)
	case path == "files" && r.Method == "GET":
		b.mu.Lock()
		defer b.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"in": b.incoming, "out": b.outgoing})
	case path == "download" && r.Method == "GET":
		b.mu.Lock()
		var x transfer
		for _, it := range b.incoming {
			if it.ID == r.URL.Query().Get("id") {
				x = it
				break
			}
		}
		b.mu.Unlock()
		if x.ID == "" {
			http.NotFound(w, r)
		} else {
			b.serve(w, x, true)
		}
	default:
		return false
	}
	return true
}
