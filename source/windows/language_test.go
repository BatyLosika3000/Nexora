package main

import (
	"fmt"
	"testing"
)

func TestEnglishLanguage(t *testing.T) {
	old := uiEnglish
	defer func() { uiEnglish = old }()
	uiEnglish = true
	if localText("Уведомления") != "Notifications" || localText("Размер всей панели") != "Overall panel size" {
		t.Fatal("missing translations")
	}
	if n, _ := zoneProgress(fmt.Sprintf(localText("Передача… %d%% · %s · %.1f МиБ/с"), 72, localText("Точка телефона"), 2.5)); n != 72 {
		t.Fatal(n)
	}
	if zoneTransport(transportUnknown, fmt.Sprintf(localText("Передача… %d%% · %s · %.1f МиБ/с"), 72, localText("Точка телефона"), 2.5)) != transportWiFi {
		t.Fatal("transport")
	}
	if localText("user message") != "user message" {
		t.Fatal("user text changed")
	}
	uiEnglish = false
	if localText("Уведомления") != "Уведомления" {
		t.Fatal("Russian unavailable")
	}
}
