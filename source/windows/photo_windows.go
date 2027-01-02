package main

import (
	"context"
	"encoding/binary"
	_ "golang.org/x/image/webp"
	"golang.org/x/sys/windows"
	"image"
	_ "image/jpeg"
	"image/png"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

func clipBitmap(h uintptr, b []byte, write uintptr) int {
	if _, e := loadRadio(); e != nil {
		return 0
	}
	addr, e := windows.GetProcAddress(nativeModule, "NX_Photo")
	if e != nil {
		return 0
	}
	n, _, _ := syscall.SyscallN(addr, h, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), write)
	runtime.KeepAlive(b)
	return int(int32(n))
}
func readPhoto(h uintptr) []byte {
	n := clipBitmap(h, make([]byte, 8), 0)
	if n == 0 {
		return nil
	}
	if n <= 8 || n > 64000008 {
		return []byte{}
	}
	b := make([]byte, n)
	if clipBitmap(h, b, 0) != n {
		return []byte{}
	}
	return b
}
func (s *Server) sendPhoto(ctx context.Context, b []byte) error {
	w, h := int(binary.LittleEndian.Uint32(b)), int(binary.LittleEndian.Uint32(b[4:]))
	p := b[8:]
	for i := 0; i < len(p); i += 4 {
		p[i], p[i+2], p[i+3] = p[i+2], p[i], 255
	}
	f, e := os.CreateTemp("", "Nexora-*.png")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	e = enc.Encode(f, &image.RGBA{Pix: p, Stride: 4 * w, Rect: image.Rect(0, 0, w, h)})
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return s.sendRoutedFile(context.WithValue(ctx, photoFlag{}, true), f.Name(), addresses(), wifiRoutes(), false, false, func(string) {})
}
