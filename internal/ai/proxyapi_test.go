package ai

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testKey = "test-only-key"

func newTestClient(t *testing.T, timeout time.Duration, handler http.HandlerFunc) *ProxyAPIClient {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	client := NewProxyAPIClient(server.URL+"/v1/", "test/model", testKey, timeout)
	// Меняем только транспорт, чтобы доверять тестовому сертификату и проверить
	// тот же запрет редиректов, который действует в рабочем клиенте.
	client.httpClient.Transport = server.Client().Transport
	return client
}

func TestProxyAPIReply(t *testing.T) {
	const prompt = "  Привет!\n🙂 "
	client := newTestClient(t, 2*time.Second, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.RequestURI() != "/v1/chat/completions" {
			t.Errorf("неверный запрос: %s %s", r.Method, r.URL.RequestURI())
		}
		if r.Header.Get("Authorization") != "Bearer "+testKey || r.Header.Get("Content-Type") != "application/json" {
			t.Error("неверные заголовки запроса")
		}
		var body struct {
			Model    string `json:"model"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("не удалось прочитать запрос: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if body.Model != "test/model" || len(body.Messages) != 1 || body.Messages[0].Role != "user" || body.Messages[0].Content != prompt {
			t.Errorf("неверное тело запроса: %+v", body)
		}
		if _, err := io.WriteString(w, `{"choices":[{"message":{"content":"  Ответ 🙂 "}},{"message":{"content":"второй вариант"}}]}`); err != nil {
			t.Errorf("не удалось записать ответ: %v", err)
		}
	})
	got, err := client.Reply(context.Background(), prompt)
	if err != nil || got != "  Ответ 🙂 " {
		t.Fatalf("Reply = %q, %v; ожидался первый ответ без изменений", got, err)
	}
}

func TestProxyAPIReplyErrors(t *testing.T) {
	for _, tt := range []struct {
		name, body, want string
		status           int
	}{
		{name: "unauthorized", status: 401, body: testKey, want: "HTTP 401"},
		{name: "rate limit", status: 429, body: testKey, want: "HTTP 429"},
		{name: "server error", status: 502, body: testKey, want: "HTTP 502"},
		{name: "API error", status: 200, body: `{"error":{"message":"` + testKey + `"}}`, want: "ошибка API"},
		{name: "bad JSON", status: 200, body: `{"choices":`, want: "JSON"},
		{name: "no choices", status: 200, body: `{"choices":[]}`, want: "нет текста"},
		{name: "empty content", status: 200, body: `{"choices":[{"message":{"content":" \n "}}]}`, want: "нет текста"},
		{name: "oversize body", status: 200, body: strings.Repeat(" ", maxResponseBytes+1), want: "лимит размера"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := newTestClient(t, 2*time.Second, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				// При превышении лимита клиент вправе закрыть соединение, не дочитав тело.
				_, _ = io.WriteString(w, tt.body)
			})
			got, err := client.Reply(context.Background(), "вопрос")
			if got != "" || err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Reply = %q, %v; ожидалась ошибка с %q", got, err, tt.want)
			}
			if strings.Contains(err.Error(), testKey) {
				t.Fatal("ошибка раскрыла тестовый секрет")
			}
		})
	}
}

func TestProxyAPIReplyDoesNotFollowRedirect(t *testing.T) {
	client := newTestClient(t, 2*time.Second, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Error("клиент прошёл по редиректу")
			return
		}
		http.Redirect(w, r, "/redirected", http.StatusTemporaryRedirect)
	})
	_, err := client.Reply(context.Background(), "вопрос")
	if err == nil || !strings.Contains(err.Error(), "HTTP 307") {
		t.Fatalf("Reply: %v; ожидалась ошибка HTTP 307", err)
	}
}

func TestProxyAPIReplyTimeout(t *testing.T) {
	client := newTestClient(t, 200*time.Millisecond, func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			return
		}
		// Заголовки уже отправлены, но тело ещё не готово: таймаут должен прервать чтение.
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
	})
	_, err := client.Reply(context.Background(), "вопрос")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Reply: %v; ожидалось превышение дедлайна", err)
	}
}

func TestProxyAPIReplyParentCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client := newTestClient(t, 2*time.Second, func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			return
		}
		cancel()
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
	})
	_, err := client.Reply(ctx, "вопрос")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Reply: %v; ожидалась отмена родительского контекста", err)
	}
}
