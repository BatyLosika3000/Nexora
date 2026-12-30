package main

import (
	"encoding/json"
	"fmt"
)

func decodePanelDraft(data string) (panelAppearance, error) {
	if len(data) > 4096 {
		return panelAppearance{}, fmt.Errorf("panel configuration too large")
	}
	var a panelAppearance
	if err := json.Unmarshal([]byte(data), &a); err != nil {
		return a, err
	}
	if a != a.normalized() || len(a.Monitor) > 128 {
		return a, fmt.Errorf("invalid panel configuration")
	}
	if a.Primary && a.Monitor != "" {
		return a, fmt.Errorf("select one display")
	}
	return a, nil
}

// The committed value and the live preview are separate. Navigating away,
// closing the editor or losing the dashboard restores the committed value.
type panelEditSession struct {
	active   bool
	original panelAppearance
}

func (s *panelEditSession) begin(v panelAppearance) panelAppearance {
	if !s.active {
		s.original = v
		s.active = true
	}
	return s.original
}
func (s *panelEditSession) finish(commit bool, v panelAppearance) (panelAppearance, bool) {
	if !s.active {
		return v, false
	}
	s.active = false
	if !commit {
		return s.original, true
	}
	return v, true
}
