package main

import (
	"fmt"
	"math"
	"strings"
	"time"
)

func zoneEase(x float64) float64 { x = 1 - min(1, max(0, x)); return 1 - x*x*x }
func zoneProgress(msg string) (int, string) {
	var n int
	if _, e := fmt.Sscanf(msg, localText("Архивация… %d%%"), &n); e == nil && n >= 0 && n <= 100 {
		return n, localText("Создаю ZIP")
	}
	if _, e := fmt.Sscanf(msg, localText("Передача… %d%%"), &n); e == nil && n >= 0 && n <= 100 {
		_, tail, _ := strings.Cut(msg, " · ")
		return n, tail
	}
	if strings.HasPrefix(msg, localText("Файл передан")) {
		return 100, localText("Жду подтверждения телефона")
	}
	return -1, msg
}

// Keep the selected data transport separate from Bluetooth control-plane logs.
type transferTransport uint8

const (
	transportUnknown transferTransport = iota
	transportBluetooth
	transportWiFi
)

func zoneTransport(current transferTransport, msg string) transferTransport {
	switch msg {
	case localText("Передача по Bluetooth"), localText("Передаю ссылку по Bluetooth…"), localText("Wi-Fi недоступен · Bluetooth"):
		return transportBluetooth
	case localText("Проверяю Wi-Fi в обоих направлениях…"):
		return transportWiFi
	}
	var channel string
	if strings.HasPrefix(msg, localText("Передача… ")) {
		_, tail, ok := strings.Cut(msg, " · ")
		if ok {
			channel, _, _ = strings.Cut(tail, " · ")
		}
	} else if strings.HasSuffix(msg, localText(" · защищённое соединение установлено")) {
		channel = strings.TrimSuffix(msg, localText(" · защищённое соединение установлено"))
	}
	switch channel {
	case "Bluetooth":
		return transportBluetooth
	case "Wi-Fi", "Wi-Fi Direct", "Wi-Fi Direct P2P", localText("Точка телефона"):
		return transportWiFi
	}
	return current
}

func zoneInterpolate(current, target, dt float64) float64 {
	v := target + (current-target)*math.Exp(-max(0, dt)*15)
	if math.Abs(v-target) < 0.002 {
		return target
	}
	return v
}

const zoneFlightDuration = 850 * time.Millisecond

// Smooth acceleration and deceleration with zero endpoint velocity.
func edgeFlight(t float64) (lift, shrink, glow float64) {
	t = max(0, min(1, t))
	u := t * t * t * (t*(t*6-15) + 10)
	return 1.22 * u, 1 - .40*u, math.Sin(math.Pi * t)
}

// Crossfade the visible content independently of geometry. A quick reversal
// starts with the actual on-screen weights, including an unfinished handoff.
type zoneStage int

const (
	zoneSource zoneStage = iota
	zoneReady
	zoneProgressCard
	zoneOutcome
	zoneReturn
)

type zoneWeights [5]float64
type zoneBlend struct {
	from     zoneWeights
	target   zoneStage
	at       time.Time
	duration time.Duration
}

func (m zoneBlend) sample(now time.Time) (zoneWeights, bool) {
	q := 1.
	if m.duration > 0 {
		q = islandEase(float64(now.Sub(m.at)) / float64(m.duration))
	}
	out := m.from
	for i := range out {
		out[i] *= 1 - q
	}
	out[m.target] += q
	return out, q < 1
}
func (m *zoneBlend) set(now time.Time, to zoneStage, d time.Duration, reduce bool) {
	if reduce {
		*m = zoneBlend{target: to}
		return
	}
	if m.target == to {
		return
	}
	old, _ := m.sample(now)
	*m = zoneBlend{from: old, target: to, at: now, duration: d}
}
