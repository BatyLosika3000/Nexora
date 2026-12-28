package main

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"
)

type slot struct {
	source  string
	until   time.Time
	text    string
	claimed bool
}
type update struct{ Status, ID string }

func (s *Server) status(id, msg string) {
	if s.notify != nil {
		s.notify(update{msg, id})
	}
}
func (s *Server) expire() {
	for id, x := range s.slots {
		if time.Now().After(x.until) {
			delete(s.slots, id)
			msg := localText("Время ответа истекло")
			if x.claimed {
				msg = localText("Нет подтверждения от телефона. Проверь чат перед повтором")
			} else if x.text != "" {
				msg = localText("Телефон не забрал ответ")
			}
			s.status(id, msg)
		}
	}
}

// The app can only confirm dispatch to the originating Android app, not chat delivery.
func replyResult(code string) string {
	switch code {
	case "ok":
		return localText("Ответ передан приложению Android. Проверь чат")
	case "stale":
		return localText("Уведомление изменилось. Выбери новое сообщение")
	case "locked":
		return localText("Телефон заблокирован. Разреши ответы при блокировке в Nexora")
	case "auth_required":
		return localText("Для этого уведомления требуется разблокированный телефон")
	case "disabled":
		return localText("Разрешение отвечать отозвано")
	case "cancelled":
		return localText("Приложение отменило действие ответа. Выбери новое уведомление")
	case "security":
		return localText("Android запретил отправку ответа")
	case "invalid_text":
		return localText("Некорректный текст ответа")
	case "timeout":
		return localText("Нет результата Android. Проверь чат перед повтором")
	default:
		return localText("Сбой отправки ответа на телефоне")
	}
}

// Return a status immediately to the Windows UI. No automatic retries of commands.
func (s *Server) enqueue(line string) (string, bool) {
	b, e := base64.StdEncoding.DecodeString(line)
	if e != nil {
		return localText("Не удалось создать команду ответа"), false
	}
	var cmd struct{ ID, Text string }
	if json.Unmarshal(b, &cmd) != nil {
		return localText("Некорректная команда ответа"), false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expire()
	x := s.slots[cmd.ID]
	if x == nil || x.claimed || x.text != "" {
		return localText("Ответ недоступен или уже обработан"), false
	}
	if strings.TrimSpace(cmd.Text) == "" || utf8.RuneCountInString(cmd.Text) > 1000 {
		return localText("Введи текст до 1000 символов"), false
	}
	x.text = cmd.Text
	s.ring()
	x.until = time.Now().Add(45 * time.Second)
	return localText("Ответ в очереди · ожидаю телефон…"), true
}
