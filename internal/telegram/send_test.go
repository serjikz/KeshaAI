package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSendMessage(t *testing.T) {
	const secret = "test-only-token"
	const path = "/bot" + secret + "/sendMessage"
	const chatID int64 = -5000000000
	for _, tt := range []struct {
		name   string
		status int
		body   string
		text   string
		want   string
	}{
		{"success", 200, `{"ok":true,"result":{"message_id":123}}`, "  Привет, *мир*!\n🙂  ", ""},
		{"Unicode limit", 200, `{"ok":true,"result":{"message_id":123}}`, strings.Repeat("я", 4096), ""},
		{"HTTP error", 502, secret, "hello", "HTTP 502"},
		{"HTTP and API error", 403, `{"ok":false,"error_code":403,"description":"` + secret + `"}`, "hello", "HTTP 403, ошибка Bot API (код 403)"},
		{"API error", 200, `{"ok":false,"error_code":400}`, "hello", "код 400"},
		{"invalid JSON", 200, `{`, "hello", "JSON"},
		{"invalid result", 200, `{"ok":true,"result":{}}`, "hello", "result"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != path || r.Header.Get("Content-Type") != "application/json" {
					t.Error("expected POST to sendMessage with Content-Type application/json")
				}
				// Независимо проверяем имена полей и отсутствие parse_mode в отправленном JSON.
				var body map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("decode request: %v", err)
				}
				var id int64
				var text string
				if err := json.Unmarshal(body["chat_id"], &id); err != nil || id != chatID {
					t.Errorf("unexpected chat_id: %d (%v)", id, err)
				}
				if err := json.Unmarshal(body["text"], &text); err != nil || text != tt.text || len(body) != 2 {
					t.Error("expected original text and only chat_id and text fields")
				}
				w.WriteHeader(tt.status)
				if _, err := io.WriteString(w, tt.body); err != nil {
					t.Errorf("write response: %v", err)
				}
			}))
			defer server.Close()
			err := sendMessage(t.Context(), server.Client(), server.URL+path, chatID, tt.text)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tt.want) || strings.Contains(err.Error(), secret) {
				t.Fatalf("expected sanitized error containing %q", tt.want)
			}
		})
	}
}

func TestSendMessageRejectsInvalidInput(t *testing.T) {
	for _, tt := range []struct {
		chatID int64
		text   string
	}{
		{0, "hello"},
		{1, ""},
		{1, strings.Repeat("я", 4097)},
	} {
		// nil допустим только потому, что проверка должна завершиться до client.Do.
		if err := sendMessage(t.Context(), nil, "http://unused.invalid", tt.chatID, tt.text); err == nil {
			t.Error("expected validation error")
		}
	}
}

func TestSendMessageCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	const secret = "test-only-token"
	err := sendMessage(ctx, newHTTPClient(), "http://unused.invalid/bot"+secret+"/sendMessage", 1, "hello")
	if !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), secret) {
		t.Fatal("expected sanitized cancellation error")
	}
}
