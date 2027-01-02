package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/lxn/walk"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
	"unsafe"
)

type tabConfig struct{ Address, Key string }

func browserPath() string { return filepath.Join(os.Getenv("LOCALAPPDATA"), "PhoneBridge", "tabs.bin") }
func installTabs() error {
	path := filepath.Join(filepath.Dir(browserPath()), tabHost+".json")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	exe := installedPath()
	if _, err := os.Stat(exe); err != nil {
		return err
	}
	if err := ensureBrowserBundle(appDir()); err != nil {
		return err
	}
	b, err := nativeHostManifest(exe)
	if err != nil {
		return err
	}
	if e := replaceFile(path, b); e != nil {
		return e
	}
	// Repair both browser registrations independently, including the registry
	// views used by 32-bit and 64-bit browser installations.
	var failures []error
	for _, brand := range []string{"Google/Chrome", "Microsoft/Edge"} {
		for _, view := range []uint32{registry.WOW64_32KEY, registry.WOW64_64KEY} {
			k, _, e := registry.CreateKey(registry.CURRENT_USER, filepath.FromSlash("Software/"+brand+"/NativeMessagingHosts/"+tabHost), registry.SET_VALUE|registry.QUERY_VALUE|view)
			if e == nil {
				if current, _, err := k.GetStringValue(""); err != nil || current != path {
					e = k.SetStringValue("", path)
				}
				k.Close()
			}
			if e != nil {
				failures = append(failures, fmt.Errorf("%s: %w", brand, e))
			}
		}
	}
	return errors.Join(failures...)
}
func tabNative() {
	defer func() { recover() }()
	m, err := readBrowser(os.Stdin)
	if err != nil {
		return
	}
	failed := browserMessage{Reason: "offline"}
	b, err := os.ReadFile(browserPath())
	if err != nil {
		writeBrowser(os.Stdout, failed)
		return
	}
	var cfg tabConfig
	if json.Unmarshal(protect(b, false), &cfg) != nil {
		return
	}
	addr, e := net.ResolveTCPAddr("tcp4", cfg.Address)
	if e != nil || !addr.IP.IsLoopback() {
		return
	}
	conn, err := net.DialTimeout("tcp4", cfg.Address, time.Second)
	if err != nil {
		writeBrowser(os.Stdout, failed)
		return
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(45 * time.Second))
	m.Key = cfg.Key
	if writeBrowser(conn, m) != nil {
		return
	}
	if m.Kind == "remote-connect" {
		conn.SetDeadline(time.Time{})
		go func() { io.Copy(conn, os.Stdin); conn.Close() }()
		io.Copy(os.Stdout, conn)
		return
	}
	answer, err := readBrowser(conn)
	if err == nil {
		writeBrowser(os.Stdout, answer)
	}
}
func listenTabs(s *Server, owner *walk.MainWindow, z *dropZone, submit func(string, chan bool)) func() {
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return func() {}
	}
	cfg := tabConfig{l.Addr().String(), generate().Token}
	b, _ := json.Marshal(cfg)
	if os.WriteFile(browserPath(), protect(b, true), 0600) != nil {
		l.Close()
		return func() {}
	}
	handle := func(c net.Conn) {
		defer c.Close()
		c.SetDeadline(time.Now().Add(45 * time.Second))
		m, e := readBrowser(c)
		if e != nil || m.Key != cfg.Key {
			return
		}
		if m.Kind == "remote-connect" {
			return
		}
		if m.Kind == "health" {
			writeBrowser(c, browserMessage{OK: true})
			return
		}
		if m.Kind == "probe" {
			// Tab move events may precede the physical mouse-up.
			for i := 0; i < 100; i++ {
				key, _, _ := edgeMouseState.Call(1)
				if key&0x8000 == 0 {
					break
				}
				time.Sleep(40 * time.Millisecond)
			}
			time.Sleep(90 * time.Millisecond)
		}
		reply := make(chan browserMessage, 1)
		owner.Synchronize(func() {
			select {
			case <-z.stop:
				return
			default:
			}
			now := time.Now()
			if z.busy {
				reply <- browserMessage{Reason: "busy"}
				return
			}
			if m.Kind == "probe" && z.enabled {
				ticket := z.gesture.claim(time.UnixMilli(m.Time), now)
				reply <- browserMessage{OK: ticket != "", Ticket: ticket}
				return
			}
			if !validLink(m.URL) || (m.Kind != "send" && !(m.Kind == "drop" && z.enabled && z.gesture.use(m.Ticket, now))) {
				reply <- browserMessage{Reason: "invalid"}
				return
			}
			if m.Kind == "drop" && !z.reduce {
				z.flight = now
				z.flightX = z.tabX
				z.flightLink = true
				z.flightEnter = 1
				z.flightHover = 1
			}
			done := make(chan bool, 1)
			submit(m.URL, done)
			go func() {
				select {
				case ok := <-done:
					reply <- browserMessage{OK: ok}
				case <-z.stop:
				}
			}()
		})
		select {
		case v := <-reply:
			writeBrowser(c, v)
		case <-time.After(39 * time.Second):
		case <-z.stop:
		}
	}
	slots := make(chan struct{}, 16)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			select {
			case slots <- struct{}{}:
				go func() { defer func() { <-slots }(); handle(c) }()
			default:
				c.Close()
			}
		}
	}()
	return func() { l.Close(); os.Remove(browserPath()) }
}
func chromeWindow() bool {
	var name [128]uint16
	n, _, _ := dropUser.NewProc("GetClassNameW").Call(uintptr(win.GetForegroundWindow()), uintptr(unsafe.Pointer(&name[0])), 128)
	return n > 0 && windows.UTF16ToString(name[:]) == "Chrome_WidgetWin_1"
}
