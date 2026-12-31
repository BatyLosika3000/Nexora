package main

import (
	"math"
	"strings"
)

// Only layout and colours are persisted. The radio snapshot stays in memory.
type phoneStyle struct {
	PhoneItems    string `json:"phoneItems"`
	PhoneGap      int    `json:"phoneGap"`
	PhoneTint     uint32 `json:"phoneTint"`
	PhoneCustom   bool   `json:"phoneCustom"`
	PhoneMono     bool   `json:"phoneMono"`
	PhoneLow      int    `json:"phoneLow"`
	PhoneRight    bool   `json:"phoneRight"`
	PhoneIdleOnly bool   `json:"phoneIdleOnly"`
	PhoneOffline  bool   `json:"phoneOffline"`
}

func (p phoneStyle) boundedPhone() phoneStyle {
	var items string
	for _, c := range p.PhoneItems {
		if strings.ContainsRune("bpzltns", c) && !strings.ContainsRune(items, c) {
			items += string(c)
		}
	}
	p.PhoneItems = items
	p.PhoneGap = min(16, max(0, p.PhoneGap))
	p.PhoneLow = min(50, max(0, p.PhoneLow))
	p.PhoneTint &= 0xffffff
	return p
}

type phoneSnapshot struct {
	Online, Known, Charging, Locked, LAN, BLE, ScreenKnown, ScreenOn bool
	Percent, Listener                                                int
}

func snapshotPhone(b Beacon, online, ble bool) phoneSnapshot {
	if !online {
		return phoneSnapshot{}
	}
	p := phoneSnapshot{Online: true, Known: b.Eco, Percent: -1, LAN: b.LAN, BLE: ble && !b.LAN}
	if !b.Eco {
		return p
	}
	if b.Battery >= 0 && b.Battery <= 100 {
		p.Percent = b.Battery
	}
	p.Charging, p.Locked, p.Listener = b.Charging, b.Locked, b.Listener
	if b.ScreenOn != nil {
		p.ScreenKnown = true
		p.ScreenOn = *b.ScreenOn
	}
	return p
}

var samplePhone = phoneSnapshot{Online: true, Known: true, Charging: true, Locked: true, BLE: true, ScreenKnown: true, Percent: 82, Listener: 1}

func (p phoneStyle) gap() float64 {
	if p.PhoneGap == 0 {
		return 9
	}
	return float64(max(4, p.PhoneGap))
}
func widgetWidth(key rune) float64 {
	switch key {
	case 'b':
		return 27
	case 'p':
		return 40
	case 'z':
		return 13
	case 't':
		return 19
	}
	return 16
}
func (p phoneStyle) widgetWidth() float64 {
	if p.PhoneItems == "" {
		return 0
	}
	w := -p.gap()
	for _, id := range p.PhoneItems {
		w += widgetWidth(id) + p.gap()
	}
	return w
}
func (a panelAppearance) widgetFrame(f islandFrame, show bool) islandFrame {
	if !show || f.Card > 0 || a.PhoneItems == "" {
		return f
	}
	if f.H > 7 {
		if !a.PhoneIdleOnly {
			f.W += a.widgetWidth() + 16
		}
		return f
	}
	return islandFrame{W: max(58, a.widgetWidth()+32), H: 38, Badge: 1}
}
func (a panelAppearance) exampleFrame(mode int) islandFrame {
	f := sampleFrame(mode)
	if mode == 0 {
		return a.widgetFrame(f, true)
	}
	return f
}

func (a panelAppearance) paintPhone(b edgeBuffer, mid, h, alpha float64, p phoneSnapshot) {
	if alpha <= 0 || h < 19 || a.PhoneItems == "" {
		return
	}
	ink := a.Text
	if a.PhoneCustom {
		ink = a.PhoneTint
	}
	good, warn := uint32(0x67e3ac), uint32(0xff796d)
	if a.PhoneMono {
		good, warn = ink, ink
	}
	x, y := mid-a.widgetWidth()/2, h/2+1.5
	if !p.Online {
		b.box(mid-6, y, 6, 6, 3, warn, alpha)
		b.box(mid+4, y, 7, 1.8, .9, a.muted(), alpha)
		return
	}
	for _, id := range a.PhoneItems {
		w := widgetWidth(id)
		cx := x + w/2
		x += w + a.gap()
		col := ink
		line := func(points ...edgePoint) {
			for i := range points {
				points[i].x += cx
				points[i].y += y
			}
			b.strokePath(points, 1.65, col, alpha)
		}
		if id != 't' && (!p.Known || id == 's' && !p.ScreenKnown || id == 'n' && p.Listener == 0) {
			b.box(cx, y, 7, 1.7, .85, ink, alpha*.65)
			continue
		}
		if id == 'b' || id == 'p' {
			if p.Charging {
				col = good
			} else if p.Percent >= 0 && p.Percent <= a.lowThreshold() {
				col = warn
			}
		}
		switch id {
		case 'p':
			b.phoneNumber(cx, y, p.Percent, col, alpha)
		case 'b':
			b.phoneOutline(cx-1, y, 22, 12, 3, 1.65, col, alpha)
			b.box(cx+12.6, y, 2, 5, 1, col, alpha)
			if p.Percent > 0 {
				fill := max(1.5, 17*float64(p.Percent)/100)
				b.box(cx-9.5+fill/2, y, fill, 7, 1, col, alpha)
			}
			if p.Percent < 0 {
				b.box(cx-1, y, 6, 1.6, .8, col, alpha)
			}
		case 'z':
			if p.Charging {
				col = good
			} else {
				alpha *= .36
			}
			line(edgePoint{1, -7}, edgePoint{-5, 1}, edgePoint{0, 1}, edgePoint{-1, 7}, edgePoint{5, -1}, edgePoint{0, -1}, edgePoint{1, -7})
			if !p.Charging {
				alpha /= .36
			}
		case 'l':
			tip := -1.
			if !p.Locked {
				tip = -4
			}
			var arch [15]edgePoint
			arch[0] = edgePoint{-4, -1}
			for i := 0; i <= 12; i++ {
				theta := math.Pi * float64(i) / 12
				arch[i+1] = edgePoint{-4 * math.Cos(theta), -3.5 - 4*math.Sin(theta)}
			}
			arch[14] = edgePoint{4, tip}
			line(arch[:]...)
			b.box(cx, y+3, 13, 9, 2, col, alpha)
			b.box(cx, y+3, 2, 4, 1, a.Background, alpha)
		case 's':
			b.phoneOutline(cx, y, 10, 14, 2.2, 1.65, col, alpha)
			if p.ScreenOn {
				b.box(cx, y-1, 6.6, 9, 1, col, alpha)
			} else {
				b.box(cx, y+4, 3, 1.4, .7, col, alpha)
			}
		case 'n':
			if p.Listener != 1 {
				col = warn
			}
			var bell [16]edgePoint
			bell[0], bell[1] = edgePoint{-6, 4}, edgePoint{-4.5, 1}
			for i := 0; i <= 10; i++ {
				theta := math.Pi * float64(i) / 10
				bell[i+2] = edgePoint{-4.5 * math.Cos(theta), -1.6 - 4.9*math.Sin(theta)}
			}
			bell[13], bell[14], bell[15] = edgePoint{4.5, 1}, edgePoint{6, 4}, bell[0]
			line(bell[:]...)
			b.box(cx, y+6.6, 4, 1.7, .85, col, alpha)
			if p.Listener != 1 {
				line(edgePoint{-7, -7}, edgePoint{7, 7})
			}
		case 't':
			if p.LAN {
				for _, r := range []float64{10, 6} {
					var pts [11]edgePoint
					for i := range pts {
						angle := (float64(i)/10 - .5) * 1.78
						pts[i] = edgePoint{r * math.Sin(angle), 5 - r*math.Cos(angle)}
					}
					line(pts[:]...)
				}
				b.box(cx, y+3.7, 3.4, 3.4, 1.7, col, alpha)
			} else {
				line(edgePoint{-5, -4}, edgePoint{4, 4}, edgePoint{-1, 8}, edgePoint{-1, -8}, edgePoint{4, -4}, edgePoint{-5, 4})
				if p.BLE {
					b.box(cx+7, y-5, 3.5, 3.5, 1.75, good, alpha)
				}
			}
		}
	}
}
func (a panelAppearance) lowThreshold() int {
	if a.PhoneLow == 0 {
		return 20
	}
	return a.PhoneLow
}
