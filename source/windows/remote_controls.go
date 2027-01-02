package main

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

func controlBox(raw string) (r [4]int) {
	a := strings.Split(raw, ",")
	if len(a) != 4 {
		return
	}
	for i, s := range a {
		v, e := strconv.Atoi(s)
		if e != nil || v < 0 || v > 10000 {
			return [4]int{}
		}
		r[i] = v
	}
	if r[0] >= r[2] || r[1] >= r[3] {
		return [4]int{}
	}
	return
}

// Only the explicit phone confirmation operation maps to the native Send
// button in the ChatGPT client. No Enter key is generated after text entry.
func chatSend(win, t remoteTarget) bool {
	if !strings.EqualFold(filepath.Base(win.path), "chatgpt.exe") || t.Kind != "button" {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(t.Name)) {
	case "send", "send message", "send prompt", "отправить", "отправить сообщение", "отправить запрос":
		return true
	}
	return false
}
func (d *remoteDesk) includeControl(t remoteTarget) bool {
	name := strings.ToLower(t.Name)
	if d.controlSearch != "" {
		return strings.Contains(name, d.controlSearch)
	}
	switch d.controlMode {
	case "fields":
		return t.Kind == "edit"
	case "actions":
		return t.Actions != ""
	case "text":
		return t.Kind == "label" || t.Actions == ""
	case "links":
		return t.Kind == "link" || t.Kind == "tabitem"
	case "history":
		if t.Kind == "list" || name == "chatgpt" {
			return false
		}
		return t.Kind == "link" || t.Kind == "option" || strings.Contains(name, "истори") || strings.Contains(name, "чат") || strings.Contains(name, "chat") || strings.Contains(name, "history") || strings.Contains(name, "sidebar") || strings.Contains(name, "боков")
	case "model":
		if t.Kind == "list" || t.Kind == "link" || t.Kind == "label" {
			return false
		}
		if t.Actions == "" {
			return false
		}
		if t.Kind == "menu" || t.Kind == "option" || t.Kind == "toggle" {
			return true
		}
		for _, word := range []string{"модел", "model", "gpt", "thinking", "instant", "рассуж", "быстр", "auto"} {
			if strings.Contains(name, word) {
				return true
			}
		}
		return false
	}
	return true
}

// Searching and semantic picking both run over the whole freshly validated
// snapshot, before pagination. No HWNDs, pixel bounds or runtime IDs go on wire.
func (d *remoteDesk) organizeControls(items []remoteTarget) []remoteTarget {
	seen := make(map[string]bool)
	rows := make([]remoteTarget, 0, len(items))
	best := 100000001
	if d.point != nil {
		d.selectedControl = ""
	}
	for _, t := range items {
		if seen[t.ID] || !d.includeControl(t) {
			continue
		}
		seen[t.ID] = true
		if chatSend(d.window, t) && t.Actions == "press" && d.g != nil && d.g.id.trustedRemote() {
			t.Actions = "sendMessage"
		}
		if p := d.point; p != nil && t.Actions != "" && !t.Off {
			box := t.box
			if box[0] <= p[0] && p[0] < box[2] && box[1] <= p[1] && p[1] < box[3] {
				area := (box[2] - box[0]) * (box[3] - box[1])
				if area > 0 && area < best {
					best = area
					d.selectedControl = t.ID
				}
			}
		}
		rows = append(rows, t)
	}
	if d.point != nil && d.selectedControl == "" {
		d.status = "uia:miss"
	}
	d.point = nil
	// Move primary actions and fields above passive labels in large documents.
	rank := func(t remoteTarget) int {
		switch {
		case d.selectedControl != "" && d.selectedControl == t.ID:
			return 0
		case t.Off:
			return 6
		case t.Kind == "edit" && t.Actions != "":
			return 1
		case t.Kind == "menu" || t.Actions == "sendMessage" || (t.Kind == "button" && strings.Contains(strings.ToLower(t.Name), "model")):
			return 2
		case t.Actions != "" && t.Kind != "link":
			return 3
		case t.Actions != "":
			return 4
		default:
			return 5
		}
	}
	slices.SortStableFunc(rows, func(a, b remoteTarget) int { return rank(a) - rank(b) })
	if d.selectedControl != "" {
		if len(rows) > 0 && rows[0].ID == d.selectedControl {
			rows[0].Sub = "uia:target"
		} else {
			d.selectedControl = ""
		}
	}
	return rows
}
