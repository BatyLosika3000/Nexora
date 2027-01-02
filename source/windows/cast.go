package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

func secret(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func newVideoListener() (net.Listener, net.Listener, string, error) { return makeListeners(nil) }
func makeTransferTLS() (*tls.Config, string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, "", err
	}
	pub, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return nil, "", err
	}
	pin := sha256.Sum256(pub)
	now := time.Now()
	cert := &x509.Certificate{Subject: pkix.Name{CommonName: "PhoneBridge Local Transfer"}, SerialNumber: big.NewInt(1), NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour * 24), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		return nil, "", err
	}
	cfg := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, SessionTicketsDisabled: true}
	return cfg, fmt.Sprintf("%s|%x|%s", secret(24), pin, secret(32)), nil
}

// File transfers need only one port. The video transport separately opens two.
func makeFileListener(out **tls.Config) (net.Listener, string, error) {
	cfg, invite, err := makeTransferTLS()
	if err != nil {
		return nil, "", err
	}
	l, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		return nil, "", err
	}
	*out = cfg
	return tls.NewListener(l, cfg), invite, nil
}
func makeListeners(out **tls.Config) (net.Listener, net.Listener, string, error) {
	cfg, invite, err := makeTransferTLS()
	if err != nil {
		return nil, nil, "", err
	}
	l, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		return nil, nil, "", err
	}
	files, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		l.Close()
		return nil, nil, "", err
	}
	if out != nil {
		*out = cfg
	}
	return tls.NewListener(l, cfg), tls.NewListener(files, cfg), fmt.Sprintf("%s|%d", invite, l.Addr().(*net.TCPAddr).Port), nil
}
func acceptVideo(ctx context.Context, l net.Listener, invite string, ch chan<- net.Conn) {
	token := strings.Split(invite, "|")[2]
	defer l.Close()
	for {
		c, e := l.Accept()
		if e != nil {
			return
		}
		c.SetDeadline(time.Now().Add(4 * time.Second))
		buf := make([]byte, len(token))
		if _, e = io.ReadFull(c, buf); e != nil || subtle.ConstantTimeCompare(buf, []byte(token)) != 1 {
			c.Close()
			continue
		}
		if _, e = c.Write([]byte{1}); e != nil {
			c.Close()
			continue
		}
		c.SetDeadline(time.Time{})
		select {
		case ch <- c:
		case <-ctx.Done():
			c.Close()
		}
		return
	}
}

type inputEvent struct {
	Kind                             string
	Action, X, Y, W, H, Code, Scroll int
	Text                             string
	On                               bool
}

func inputBytes(v inputEvent) []byte {
	var b []byte
	put16 := func(n int) { b = binary.BigEndian.AppendUint16(b, uint16(n)) }
	put32 := func(n int) { b = binary.BigEndian.AppendUint32(b, uint32(n)) }
	switch v.Kind {
	case "touch", "scroll":
		if v.W < 1 || v.W > 8192 || v.H < 1 || v.H > 8192 || v.X < 0 || v.X >= v.W || v.Y < 0 || v.Y >= v.H {
			return nil
		}
		if v.Kind == "touch" {
			if v.Action < 0 || v.Action > 2 {
				return nil
			}
			// Generic emulated touchscreen pointer ID -1.
			b = []byte{2, byte(v.Action)}
			b = binary.BigEndian.AppendUint64(b, ^uint64(0))
			put32(v.X)
			put32(v.Y)
			put16(v.W)
			put16(v.H)
			pressure := 65535
			if v.Action == 1 {
				pressure = 0
			}
			put16(pressure)
			put32(0)
			put32(0)
		} else {
			if v.Scroll != 1 && v.Scroll != -1 {
				return nil
			}
			b = []byte{3}
			put32(v.X)
			put32(v.Y)
			put16(v.W)
			put16(v.H)
			put16(0)
			put16(v.Scroll * 4096)
			put32(0)
		}
	case "key":
		switch v.Code {
		case 3, 4, 19, 20, 21, 22, 23, 24, 25, 61, 62, 66, 67, 82, 92, 93, 111, 112, 122, 123, 187:
		default:
			return nil
		}
		for _, a := range []byte{0, 1} {
			b = append(b, 0, a)
			put32(v.Code)
			put32(0)
			put32(0)
		}
	case "text":
		if len(v.Text) == 0 || len(v.Text) > 4096 {
			return nil
		}
		// Explicit text entry through Android clipboard/paste.
		b = []byte{9}
		b = binary.BigEndian.AppendUint64(b, 0)
		b = append(b, 1)
		put32(len(v.Text))
		b = append(b, []byte(v.Text)...)
	case "power":
		b = []byte{10, 0}
		if v.On {
			b[1] = 1
		}
	default:
		return nil
	}
	return b
}

//go:embed viewer.html
var viewer string

//go:embed viewer-en.html
var viewerEnglish string

func display(parent context.Context, c net.Conn, box *fileBox, report func(string), launch func(string) bool) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	var writes sync.Mutex
	send := func(b []byte) error {
		writes.Lock()
		defer writes.Unlock()
		c.SetWriteDeadline(time.Now().Add(2 * time.Second))
		_, e := c.Write(b)
		return e
	}
	defer func() { send([]byte{10, 1}); c.Close() }()
	go func() { <-ctx.Done(); c.Close() }()
	c.SetReadDeadline(time.Now().Add(20 * time.Second))
	codec := make([]byte, 4)
	if _, err := io.ReadFull(c, codec); err != nil {
		return fmt.Errorf("%s", localText("Телефон подключён, но захват не запустился. Проверь Shizuku и MIUI"))
	}
	if string(codec) != "h264" {
		return fmt.Errorf("%s", localText("Телефон не предоставил поток H.264"))
	}
	c.SetReadDeadline(time.Time{})
	local, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer local.Close()
	host := local.Addr().String()
	origin := "http://" + host
	prefix := "/" + secret(24) + "/"
	var alive atomic.Int64
	alive.Store(time.Now().UnixNano())
	var used atomic.Bool
	srv := &http.Server{ReadHeaderTimeout: 4 * time.Second, MaxHeaderBytes: 8192, IdleTimeout: 10 * time.Second}
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || !strings.HasPrefix(r.URL.Path, prefix) || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != origin) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; img-src 'self' blob: data:; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		path := strings.TrimPrefix(r.URL.Path, prefix)
		if box != nil && box.browser(w, r, path) {
			return
		}
		alive.Store(time.Now().UnixNano())
		switch {
		case path == "" && r.Method == "GET":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			if uiEnglish {
				io.WriteString(w, viewerEnglish)
			} else {
				io.WriteString(w, viewer)
			}
		case path == "video" && r.Method == "GET":
			if !used.CompareAndSwap(false, true) {
				http.Error(w, localText("Один экран на сеанс"), 409)
				return
			}
			defer cancel()
			w.Header().Set("Content-Type", "application/octet-stream")
			flusher, ok := w.(http.Flusher)
			if !ok {
				return
			}
			flusher.Flush()
			// Validates each frame size before sending it to the browser.
			head := make([]byte, 12)
			for {
				if ctx.Err() != nil {
					return
				}
				if _, e := io.ReadFull(c, head); e != nil {
					return
				}
				n := binary.BigEndian.Uint32(head[8:])
				if head[0]&128 != 0 {
					n = 0
				}
				if n > 8*1024*1024 {
					return
				}
				if _, e := w.Write(head); e != nil {
					return
				}
				if n > 0 {
					if _, e := io.CopyN(w, c, int64(n)); e != nil {
						return
					}
				}
				flusher.Flush()
			}
		case path == "control" && r.Method == "POST":
			var v inputEvent
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&v) != nil {
				w.WriteHeader(400)
				return
			}
			b := inputBytes(v)
			if len(b) == 0 {
				w.WriteHeader(400)
				return
			}
			if send(b) != nil {
				cancel()
				w.WriteHeader(503)
				return
			}
			w.WriteHeader(204)
		case path == "alive" && r.Method == "POST":
			w.WriteHeader(204)
		case path == "stop" && r.Method == "POST":
			send([]byte{10, 1})
			w.WriteHeader(204)
			// Flush the browser acknowledgement before closing the local HTTP server.
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			cancel()
		default:
			http.NotFound(w, r)
		}
	})
	defer srv.Close()
	go srv.Serve(local)
	if !launch(origin + prefix) {
		return fmt.Errorf("%s", localText("Не удалось открыть браузер"))
	}
	report(localText("Экран открыт · TLS 1.3 · до 60 FPS"))
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if time.Since(time.Unix(0, alive.Load())) > 18*time.Second {
				return fmt.Errorf("%s", localText("Окно экрана закрыто или браузер недоступен"))
			}
		}
	}
}
