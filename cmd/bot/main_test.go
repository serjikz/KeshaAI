package main

import (
	"bytes"
	"errors"
	"log"
	"strings"
	"testing"

	"KeshaAI/internal/telegram"
)

func TestEchoUpdate(t *testing.T) {
	const chatID = -5000000000
	const text = "  Привет, *мир*!\n🙂  "
	sendErr := errors.New("send failed")
	for _, tt := range []struct {
		name  string
		msg   *telegram.Message
		calls int
		err   error
		log   string
	}{
		{name: "unsupported update"},
		{name: "message without text", msg: &telegram.Message{Chat: telegram.Chat{ID: chatID}}},
		{name: "whitespace only", msg: &telegram.Message{Text: " \t\n"}},
		{name: "echo to chat, not sender", msg: &telegram.Message{Chat: telegram.Chat{ID: chatID}, From: &telegram.User{ID: 17, Username: "example_user"}, Text: text}, calls: 1,
			log: `Получено текстовое сообщение: update_id=42 chat_id=-5000000000 sender=user_id=17 @example_user text="  Привет, *мир*!\n🙂  "` + "\n"},
		{name: "failed send without retry", msg: &telegram.Message{Chat: telegram.Chat{ID: chatID}, Text: text}, calls: 1, err: sendErr,
			log: `Получено текстовое сообщение: update_id=42 chat_id=-5000000000 sender=отправитель не указан text="  Привет, *мир*!\n🙂  "` + "\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			var output bytes.Buffer
			logger := log.New(&output, "", 0)
			// Подменяем отправку: проверяем именно выбор чата и исходный текст, без сети.
			err := echoUpdate(telegram.Update{ID: 42, Message: tt.msg}, func(id int64, body string) error {
				calls++
				if id != chatID || body != text {
					t.Errorf("send(%d, %q), want send(%d, %q)", id, body, chatID, text)
				}
				return tt.err
			}, logger)
			if got := output.String(); got != tt.log {
				t.Errorf("log = %q, want %q", got, tt.log)
			}
			if calls != tt.calls || !errors.Is(err, tt.err) {
				t.Fatalf("calls=%d err=%v; want calls=%d err=%v", calls, err, tt.calls, tt.err)
			}
			if err != nil && !strings.Contains(err.Error(), "update_id=42") {
				t.Errorf("missing update ID: %v", err)
			}
		})
	}
}
