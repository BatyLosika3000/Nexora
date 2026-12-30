package main

import "fmt"

// Keep all recently received Android notifications in memory, but only
// the most recent revision of an Android notification is actionable.
func mergeNotification(history []Note, n Note) []Note {
	if n.ID != "" {
		for i, old := range history {
			if old.ID == n.ID {
				history = append(history[:i], history[i+1:]...)
				break
			}
		}
	}
	if n.Source != "" {
		for i, old := range history {
			if old.Source == n.Source && old.App == n.App && old.Title == n.Title && old.Body == n.Body {
				history = append(history[:i], history[i+1:]...)
				break
			}
		}
	}
	history = append([]Note{n}, history...)
	if len(history) > 256 {
		history = history[:256]
	}
	return history
}
func hasReply(notes []Note, id string) bool {
	for _, n := range notes {
		if n.ID == id && n.Reply {
			return true
		}
	}
	return false
}

// The ID is local and stable for one Android share operation. Only completed
// (verified and published) files reach this helper.
func receivedFileNote(history []Note, id, name string, now int64) Note {
	count := 1
	for _, old := range history {
		if old.ID == id && old.FileCount > 0 {
			count += old.FileCount
			break
		}
	}
	return receivedSummary(id, name, now, count)
}
func receivedSummary(id, name string, now int64, count int) Note {
	n := Note{ID: id, App: "Nexora", Title: localText("Файл получен"), Body: name, Time: now, FileCount: count}
	if count > 1 {
		n.Title = fmt.Sprintf(localText("Получено файлов: %d"), count)
		n.Body = localText("Последний: ") + name
	}
	return n
}
