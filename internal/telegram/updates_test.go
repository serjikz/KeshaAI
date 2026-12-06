// updates_test.go проверяет запрос getUpdates через локальный HTTP-сервер
// и поведение цикла опроса с подставным источником событий. Реальный токен не нужен.
package telegram

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestGetUpdates(t *testing.T) {
	const path = "/bottest-only-token/getUpdates"
	for _, tt := range []struct {
		name   string
		status int
		body   string
		count  int
	}{
		{"message", 200, `{"ok":true,"result":[{"update_id":43,"callback_query":{}},{"update_id":42,"message":{"chat":{"id":-5000000000},"text":"Привет","from":{"id":6000000000,"username":"example_user"}}},{"update_id":44,"message":{"chat":{"id":-5000000000},"text":"Без отправителя"}},{"update_id":45,"message":{"chat":{"id":-5000000000},"text":"Без никнейма","from":{"id":7000000000}}}]}`, 4},
		{"empty", 200, `{"ok":true,"result":[]}`, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				if r.Method != http.MethodGet || r.URL.Path != path || q.Get("offset") != "42" || q.Get("timeout") != "25" || q.Get("allowed_updates") != `["message"]` {
					t.Error("unexpected getUpdates request")
				}
				w.WriteHeader(tt.status)
				fmt.Fprint(w, tt.body)
			}))
			defer server.Close()
			updates, err := getUpdates(context.Background(), server.Client(), server.URL+path, 42)
			if err != nil || len(updates) != tt.count {
				t.Fatalf("got %v, %v; want %d updates", updates, err, tt.count)
			}
			if tt.count > 0 {
				// Сервер отдаёт события не по порядку и без message у одного из них.
				msg := updates[0].Message
				if updates[0].ID != 42 || msg == nil || msg.Chat.ID != -5000000000 || msg.Text != "Привет" || updates[1].Message != nil {
					t.Fatalf("unexpected decoded updates: %+v", updates)
				}
				// Отсутствие from и отсутствие username — два разных случая.
				if msg.From == nil || *msg.From != (User{ID: 6000000000, Username: "example_user"}) {
					t.Fatalf("unexpected sender: %+v", msg.From)
				}
				if msg := updates[2].Message; msg == nil || msg.From != nil {
					t.Fatalf("expected a message without sender: %+v", msg)
				}
				if msg := updates[3].Message; msg == nil || msg.From == nil || *msg.From != (User{ID: 7000000000}) {
					t.Fatalf("expected a sender without username: %+v", msg)
				}
			}
		})
	}
}

func TestGetUpdatesErrors(t *testing.T) {
	for _, tt := range []struct {
		name      string
		status    int
		body      string
		want      string
		temporary bool
		retry     time.Duration
	}{
		{"rate limit", 429, `{"ok":false,"error_code":429,"description":"test-only-token","parameters":{"retry_after":45}}`, "HTTP 429", true, 45 * time.Second},
		{"gateway", 502, `test-only-token`, "HTTP 502", true, 0},
		{"API error", 200, `{"ok":false,"error_code":401}`, "код 401", false, 0},
		{"malformed", 200, `!test-only-token`, "JSON", false, 0},
		{"missing result", 200, `{"ok":true}`, "result", false, 0},
		{"invalid id", 200, `{"ok":true,"result":[{}]}`, "update_id", false, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				fmt.Fprint(w, tt.body)
			}))
			defer server.Close()
			_, err := getUpdates(context.Background(), server.Client(), server.URL+"/bottest-only-token/getUpdates", 0)
			// Подставной секрет в URL и теле ошибки не должен попасть в диагностику.
			if err == nil || !strings.Contains(err.Error(), tt.want) || strings.Contains(err.Error(), "test-only-token") {
				t.Fatalf("expected sanitized error containing %q", tt.want)
			}
			var failure *pollError
			if errors.As(err, &failure) {
				if failure.temporary != tt.temporary || failure.retryAfter != tt.retry {
					t.Fatalf("unexpected retry policy: %+v", failure)
				}
			} else if tt.temporary {
				t.Fatal("expected retryable error")
			}
		})
	}
}

func TestPollOffset(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var offsets, handled []int64
	// Имитируем две пачки с повтором ID 42 и проверяем offset следующего запроса.
	err := poll(ctx, func(_ context.Context, offset int64) ([]Update, error) {
		offsets = append(offsets, offset)
		switch len(offsets) {
		case 1:
			return []Update{{ID: 41, Message: &Message{Text: "hello"}}, {ID: 42}}, nil
		case 2:
			return []Update{{ID: 42}, {ID: 44, Message: &Message{Text: "again"}}}, nil
		default:
			cancel()
			return nil, ctx.Err()
		}
	}, func(update Update) error {
		handled = append(handled, update.ID)
		return nil
	}, nil)
	if !errors.Is(err, context.Canceled) || !slices.Equal(offsets, []int64{0, 43, 45}) || !slices.Equal(handled, []int64{41, 42, 44}) {
		t.Fatalf("offsets=%v handled=%v err=%v", offsets, handled, err)
	}
}

func TestPollStopsAtHandlerError(t *testing.T) {
	want := errors.New("handler failed")
	err := poll(context.Background(), func(_ context.Context, offset int64) ([]Update, error) {
		if offset != 0 {
			t.Fatalf("advanced offset after handler error: %d", offset)
		}
		return []Update{{ID: 1}, {ID: 2}}, nil
	}, func(update Update) error {
		if update.ID != 1 {
			t.Fatal("handled an update after failure")
		}
		return want
	}, nil)
	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}

func TestPollCancelsRetry(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// Пауза от Telegram больше внутреннего лимита. Отменяем её, не ожидая 45 секунд.
	const retryAfter = 45 * time.Second
	err := poll(ctx, func(context.Context, int64) ([]Update, error) {
		return nil, &pollError{err: errors.New("rate limit"), temporary: true, retryAfter: retryAfter}
	}, nil, func(_ error, delay time.Duration) {
		if delay != retryAfter {
			t.Fatalf("got retry delay %v, want %v", delay, retryAfter)
		}
		cancel()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want cancellation", err)
	}
}

func TestPollCancelsRequest(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		// Отменяем после получения запроса, чтобы проверить именно ожидание ответа.
		cancel()
		<-r.Context().Done()
	}))
	defer server.Close()
	err := poll(ctx, func(ctx context.Context, offset int64) ([]Update, error) {
		return getUpdates(ctx, server.Client(), server.URL, offset)
	}, nil, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want cancellation", err)
	}
}
