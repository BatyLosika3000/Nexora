package main

import (
	"testing"
)

func TestPanelMotion(t *testing.T) {
	if zoneEase(-1) != 0 || zoneEase(1) != 1 || zoneEase(2) != 1 {
		t.Fatal("bounds")
	}
	last := 0.
	for i := 0; i <= 100; i++ {
		v := zoneEase(float64(i) / 100)
		if v < last || v > 1 {
			t.Fatal("ease")
		}
		last = v
	}
	x := 0.
	for i := 0; i < 60; i++ {
		v := zoneInterpolate(x, 1, .016)
		if v < x || v > 1 {
			t.Fatal("overshoot")
		}
		x = v
	}
	if x != 1 {
		t.Fatal("settle")
	}
}
func TestPanelProgress(t *testing.T) {
	for _, v := range []struct {
		msg     string
		percent int
		detail  string
	}{
		{"Передача… 73% · Wi-Fi · 8.6 МиБ/с", 73, "Wi-Fi · 8.6 МиБ/с"},
		{"Передача… 9% · Bluetooth · 67 КиБ/с", 9, "Bluetooth · 67 КиБ/с"},
		{"Файл передан · жду подтверждение", 100, "Жду подтверждения телефона"},
		{"Подготовка…", -1, "Подготовка…"},
	} {
		p, d := zoneProgress(v.msg)
		if p != v.percent || d != v.detail {
			t.Fatal(p, d)
		}
	}
}

func TestEdgeFlight(t *testing.T) {
	start, scale, glow := edgeFlight(0)
	if start != 0 || scale != 1 || glow != 0 {
		t.Fatal("bad starting pose")
	}
	end, scale, _ := edgeFlight(1)
	if end < 1 || scale <= 0 || scale >= 1 {
		t.Fatal("card still visible")
	}
	last := 0.
	for i := 0; i <= 100; i++ {
		lift, scale, pulse := edgeFlight(float64(i) / 100)
		if lift < last || scale < .5 || pulse < 0 || pulse > 1 {
			t.Fatal("motion bounds", i)
		}
		last = lift
	}
}

func TestTransferTransport(t *testing.T) {
	channel := transportUnknown
	for _, v := range []struct {
		msg  string
		want transferTransport
	}{
		{"Подготовка файла…", transportUnknown},
		{"Проверяю Wi-Fi в обоих направлениях…", transportWiFi},
		{"Параметры переданы по Bluetooth · подтверди сеть, если Android запросит", transportWiFi},
		{"Передача… 73% · Wi-Fi Direct P2P · 8.6 МиБ/с", transportWiFi},
		{"Точка телефона · защищённое соединение установлено", transportWiFi},
		{"Wi-Fi недоступен · Bluetooth", transportBluetooth},
		{"Передача… 9% · Bluetooth · 67 КиБ/с", transportBluetooth},
		{"Файл передан · жду подтверждение", transportBluetooth},
	} {
		channel = zoneTransport(channel, v.msg)
		if channel != v.want {
			t.Fatal(v.msg, channel, v.want)
		}
	}
	if zoneTransport(transportUnknown, "Передаю ссылку по Bluetooth…") != transportBluetooth {
		t.Fatal("link")
	}
}
