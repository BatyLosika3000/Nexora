package main

import (
	"golang.org/x/sys/windows"
	"io"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var ws = windows.NewLazySystemDLL("ws2_32.dll")
var accept = ws.NewProc("accept")
var recv = ws.NewProc("recv")
var sendBytes = ws.NewProc("send")

type channel struct {
	h             windows.Handle
	mu            sync.Mutex
	timer         *time.Timer
	closed        bool
	authenticated atomic.Bool
}

func (c *channel) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		c.closed = true
		windows.Closesocket(c.h)
	}
}
func (c *channel) Read(b []byte) (int, error) {
	n, _, e := recv.Call(uintptr(c.h), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 0)
	if int32(n) < 0 {
		return 0, e
	}
	if n == 0 {
		return 0, io.EOF
	}
	if c.authenticated.Load() {
		c.timer.Reset(40 * time.Second)
	}
	return int(n), nil
}
func (c *channel) Write(b []byte) (int, error) {
	total := 0
	for len(b) > 0 {
		n, _, e := sendBytes.Call(uintptr(c.h), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 0)
		if int32(n) <= 0 {
			return total, e
		}
		total += int(n)
		b = b[n:]
	}
	return total, nil
}
func startBT() windows.Handle {
	var data windows.WSAData
	if err := windows.WSAStartup(0x202, &data); err != nil {
		panic(err)
	}
	success := false
	defer func() {
		if !success {
			windows.WSACleanup()
		}
	}()
	h, err := windows.Socket(windows.AF_BTH, windows.SOCK_STREAM, 3)
	if err != nil {
		panic(err)
	}
	defer func() {
		if !success {
			windows.Closesocket(h)
		}
	}()
	if err = windows.Bind(h, &windows.SockaddrBth{Port: 0xffffffff}); err != nil {
		panic(err)
	}
	if err = windows.Listen(h, 5); err != nil {
		panic(err)
	}
	var raw windows.RawSockaddrBth
	size := int32(unsafe.Sizeof(raw))
	if r, _, e := ws.NewProc("getsockname").Call(uintptr(h), uintptr(unsafe.Pointer(&raw)), uintptr(unsafe.Pointer(&size))); int32(r) != 0 {
		panic(e)
	}
	guid, err := windows.GUIDFromString("{22ACFA9D-52BD-457E-AE5B-BF5B140CA406}")
	if err != nil {
		panic(err)
	}
	name, _ := windows.UTF16PtrFromString("PhoneBridge")
	addr := windows.CSAddrInfo{SocketType: 1, Protocol: 3}
	var storage syscall.RawSockaddrAny
	*(*windows.RawSockaddrBth)(unsafe.Pointer(&storage)) = raw
	addr.LocalAddr = windows.SocketAddress{Sockaddr: &storage, SockaddrLength: size}
	q := windows.WSAQUERYSET{ServiceInstanceName: name, ServiceClassId: &guid, NameSpace: windows.NS_BTH, NumberOfCsAddrs: 1, SaBuffer: &addr}
	q.Size = uint32(unsafe.Sizeof(q))
	if r, _, e := ws.NewProc("WSASetServiceW").Call(uintptr(unsafe.Pointer(&q)), 0, 0); int32(r) != 0 {
		panic(e)
	}
	success = true
	runtime.KeepAlive(q)
	return h
}
func (c *channel) markAuthenticated() { c.authenticated.Store(true); c.timer.Reset(40 * time.Second) }
func (s *Server) serve(h windows.Handle) {
	slots := make(chan struct{}, 8)
	for {
		fd, _, _ := accept.Call(uintptr(h), 0, 0)
		if fd == ^uintptr(0) {
			s.notify(update{localText("Восстанавливаю Bluetooth…"), ""})
			return
		}
		select {
		case slots <- struct{}{}:
		default:
			windows.Closesocket(windows.Handle(fd))
			continue
		}
		go func(c *channel) {
			defer func() { <-slots }()
			c.timer = time.AfterFunc(12*time.Second, c.close)
			defer c.timer.Stop()
			defer c.close()
			s.session(c)
		}(&channel{h: windows.Handle(fd)})
	}
}
