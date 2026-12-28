package main

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"syscall"
	"time"
)

type wifiTrace struct {
	mu    sync.Mutex
	start time.Time
	lines []string
}

func (d *wifiTrace) log(msg string) {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.lines) >= 512 {
		d.lines = d.lines[1:]
	}
	if len(d.lines) < 512 {
		d.lines = append(d.lines, fmt.Sprintf(localText("%.1f с  %s"), time.Since(d.start).Seconds(), msg))
	}
}
func (s *Server) diagnostics() string {
	s.mu.Lock()
	d := s.trace
	s.mu.Unlock()
	if d == nil {
		return localText("Сначала запусти проверку Wi-Fi или передай файл.")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return strings.Join(d.lines, "\r\n")
}
func wifiFailure(err error) string {
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return localText("истекло время ожидания")
	}
	if errors.Is(err, syscall.ECONNREFUSED) {
		return localText("подключение отклонено")
	}
	if errors.Is(err, syscall.ENETUNREACH) || errors.Is(err, syscall.EHOSTUNREACH) {
		return localText("нет маршрута")
	}
	if errors.Is(err, syscall.EACCES) {
		return localText("доступ запрещён")
	}
	if strings.Contains(err.Error(), "tls:") {
		return localText("ошибка TLS")
	}
	return localText("соединение прервано")
}
