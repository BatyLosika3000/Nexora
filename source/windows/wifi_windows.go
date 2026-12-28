package main

import (
	"context"
	"fmt"
	"golang.org/x/sys/windows"
	"html"
	"net"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var wlan = windows.NewLazySystemDLL("wlanapi.dll")

//go:uintptrescapes
func wcall(name string, args ...uintptr) error {
	p := wlan.NewProc(name)
	if e := p.Find(); e != nil {
		return e
	}
	r, _, _ := p.Call(args...)
	if r != 0 {
		return syscall.Errno(r)
	}
	return nil
}

type wlanIface struct {
	ID          windows.GUID
	Description [256]uint16
	State       uint32
}
type wifiClient struct {
	h          uintptr
	id         windows.GUID
	prev, ssid string
}
type wifiParams struct {
	Mode        uint32
	Profile     *uint16
	SSID, BSS   uintptr
	Kind, Flags uint32
}

func openWiFi() (*wifiClient, error) {
	w := new(wifiClient)
	var version uint32
	if err := wcall("WlanOpenHandle", 2, 0, uintptr(unsafe.Pointer(&version)), uintptr(unsafe.Pointer(&w.h))); err != nil {
		return nil, err
	}
	var list *struct {
		Count, Index uint32
		First        wlanIface
	}
	if err := wcall("WlanEnumInterfaces", w.h, 0, uintptr(unsafe.Pointer(&list))); err != nil {
		w.close()
		return nil, err
	}
	defer wcall("WlanFreeMemory", uintptr(unsafe.Pointer(list)))
	if list.Count == 0 {
		w.close()
		return nil, fmt.Errorf("%s", localText("Не найден Wi-Fi адаптер"))
	}
	if list.Count > 256 {
		w.close()
		return nil, fmt.Errorf("%s", localText("Не удалось проверить адаптеры"))
	}
	interfaces := unsafe.Slice(&list.First, int(list.Count))
	states := make([]uint32, len(interfaces))
	for i, v := range interfaces {
		states[i] = v.State
	}
	idx := freeWLAN(states)
	if idx < 0 {
		w.close()
		return nil, fmt.Errorf("%s", localText("Свободного Wi-Fi интерфейса нет. Активную сеть не отключаю"))
	}
	w.id = interfaces[idx].ID
	return w, nil
}
func (w *wifiClient) current() (string, string, error) {
	var p *struct {
		State, Mode uint32
		Name        [256]uint16
		Length      uint32
		SSID        [32]byte
	}
	var n uint32
	if e := wcall("WlanQueryInterface", w.h, uintptr(unsafe.Pointer(&w.id)), 7, 0, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&p)), 0); e != nil {
		return "", "", e
	}
	defer wcall("WlanFreeMemory", uintptr(unsafe.Pointer(p)))
	if p.Length > 32 {
		return "", "", fmt.Errorf("SSID")
	}
	return windows.UTF16ToString(p.Name[:]), string(p.SSID[:p.Length]), nil
}
func (w *wifiClient) connect(mode uint32, profile string) error {
	name, e := windows.UTF16PtrFromString(profile)
	if e != nil {
		return e
	}
	param := &wifiParams{Mode: mode, Profile: name, Kind: 1}
	e = wcall("WlanConnect", w.h, uintptr(unsafe.Pointer(&w.id)), uintptr(unsafe.Pointer(param)), 0)
	runtime.KeepAlive(param)
	return e
}
func (w *wifiClient) close() {
	if w.ssid != "" {
		if _, current, e := w.current(); e == nil && current == w.ssid {
			wcall("WlanDisconnect", w.h, uintptr(unsafe.Pointer(&w.id)), 0)
		}
	}
	wcall("WlanCloseHandle", w.h, 0)
}
func (w *wifiClient) free() bool {
	var p *uint32
	var n uint32
	if wcall("WlanQueryInterface", w.h, uintptr(unsafe.Pointer(&w.id)), 6, 0, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&p)), 0) != nil || p == nil {
		return false
	}
	defer wcall("WlanFreeMemory", uintptr(unsafe.Pointer(p)))
	return n >= 4 && *p == 4
}
func (w *wifiClient) gateway() string {
	n := uint32(65536)
	buf := make([]byte, n)
	a := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
	if windows.GetAdaptersAddresses(windows.AF_INET, 0x80, 0, a, &n) != nil {
		return ""
	}
	for ; a != nil; a = a.Next {
		if !strings.EqualFold(windows.BytePtrToString(a.AdapterName), w.id.String()) || a.FirstUnicastAddress == nil {
			continue
		}
		addr := a.FirstUnicastAddress.Address.Sockaddr
		if addr != nil {
			ip := net.IP((*syscall.RawSockaddrInet4)(unsafe.Pointer(addr)).Addr[:])
			if ip.IsPrivate() {
				return ip.String()
			}
		}
	}
	return ""
}
func (w *wifiClient) join(ctx context.Context, b Beacon) (string, error) {
	if len(b.SSID) < 1 || len(b.SSID) > 32 || len(b.Password) < 8 || len(b.Password) > 63 {
		return "", fmt.Errorf("%s", localText("Некорректные данные точки доступа"))
	}
	profile := fmt.Sprintf(`<?xml version="1.0"?><WLANProfile xmlns="http://www.microsoft.com/networking/WLAN/profile/v1"><name>PhoneBridge</name><SSIDConfig><SSID><hex>%X</hex></SSID></SSIDConfig><connectionType>ESS</connectionType><connectionMode>manual</connectionMode><MSM><security><authEncryption><authentication>WPA2PSK</authentication><encryption>AES</encryption><useOneX>false</useOneX></authEncryption><sharedKey><keyType>passPhrase</keyType><protected>false</protected><keyMaterial>%s</keyMaterial></sharedKey></security></MSM></WLANProfile>`, []byte(b.SSID), html.EscapeString(b.Password))
	if !w.free() {
		return "", fmt.Errorf("%s", localText("Адаптер уже занят, сеть оставлена без изменений"))
	}
	before := w.gateway()
	if e := w.connect(1, profile); e != nil {
		return "", e
	}
	w.ssid = b.SSID
	for i := 0; i < 24; i++ {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
		if _, name, err := w.current(); name == b.SSID || (err != nil && before != w.gateway()) {
			if ip := w.gateway(); ip != "" {
				return ip, nil
			}
		}
	}
	return "", fmt.Errorf("%s", localText("Нет соединения с локальной точкой. Проверь Wi-Fi и доступ Windows к расположению"))
}
