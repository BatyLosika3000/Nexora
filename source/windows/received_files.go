package main

import (
	"os"
	"path/filepath"
)

// Private immutable snapshots let the disk check run outside the window thread.
type receivedPaths []string

func addReceived(history []Note, id, path string, now int64) Note {
	var paths receivedPaths
	for _, old := range history {
		if old.ID == id && old.received != nil {
			for _, p := range *old.received {
				if p != path {
					paths = append(paths, p)
				}
			}
			break
		}
	}
	return fileCard(id, append(paths, path), now)
}
func fileCard(id string, paths receivedPaths, now int64) Note {
	n := receivedSummary(id, filepath.Base(paths[len(paths)-1]), now, len(paths))
	n.received = &paths
	return n
}
func checkReceived(n Note) (Note, bool) {
	if n.received == nil {
		return n, false
	}
	var kept receivedPaths
	available := false
	for _, path := range *n.received {
		info, err := os.Stat(path)
		if os.IsNotExist(err) || err == nil && !info.Mode().IsRegular() {
			continue
		}
		kept = append(kept, path)
		available = available || err == nil
	}
	if len(kept) == 0 {
		return Note{}, false
	}
	if len(kept) == n.FileCount {
		return n, available
	}
	return fileCard(n.ID, kept, n.Time), available
}

// Snapshot only locally received files. A notification from the phone may
// contain the same name or icon, but must never be treated as a local file.
func receivedSnapshot(history []Note) []Note {
	var cards []Note
	for _, n := range history {
		if n.received != nil {
			cards = append(cards, n)
		}
	}
	return cards
}
func currentFileIndex(history []Note, old Note) int {
	idx := selectedNoteIndex(history, old.ID)
	if idx < 0 || old.received == nil || history[idx].received != old.received {
		return -1
	}
	return idx
}
