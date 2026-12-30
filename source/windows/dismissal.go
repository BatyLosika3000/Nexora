package main

// Disabling replies is not dismissal. Only explicit revision IDs from the
// paired device remove cards, including messages that never had reply actions.
func (s *Server) acceptDismissals(p packet) string {
	if len(p.CloseBatch) != 36 || len(p.ClosedIDs) == 0 || len(p.ClosedIDs) > 32 {
		return ""
	}
	for _, id := range p.ClosedIDs {
		if len(id) != 36 {
			return ""
		}
	}
	if s.closed == nil {
		s.closed = make(map[string]bool)
	}
	batch := make(map[string]bool)
	for _, id := range p.ClosedIDs {
		if s.closed[id] {
			continue
		}
		s.closed[id] = true
		s.closeOrder = append(s.closeOrder, id)
		if len(s.closeOrder) > 512 {
			delete(s.closed, s.closeOrder[0])
			s.closeOrder = s.closeOrder[1:]
		}
		delete(s.slots, id)
		batch[id] = true
	}
	if len(batch) > 0 && s.dismissNotes != nil {
		s.dismissNotes(batch)
	}
	return p.CloseBatch
}

func withoutDismissed(notes []Note, closed map[string]bool) []Note {
	out := make([]Note, 0, len(notes))
	for _, n := range notes {
		if !closed[n.ID] || n.Source == "" {
			out = append(out, n)
		}
	}
	return out
}
