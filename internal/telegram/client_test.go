package telegram

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// go test находит функции Test... в файлах *_test.go. Здесь каждый элемент
// среза описывает вход и ожидаемый результат одного сценария.
func TestGetMe(t *testing.T) {
	const secret = "test-only-token"
	const path = "/bot" + secret + "/getMe"
	tests := []struct {
		name    string
		status  int
		body    string
		want    Bot
		wantErr string
	}{
		{name: "success", status: 200, body: `{"ok":true,"result":{"id":5000000000,"first_name":"Test","username":"ExampleBot"}}`, want: Bot{ID: 5000000000, FirstName: "Test", Username: "ExampleBot"}},
		{name: "HTTP error", status: 502, body: secret, wantErr: "HTTP 502"},
		{name: "HTTP and API error", status: 401, body: `{"ok":false,"error_code":401,"description":"` + secret + `"}`, wantErr: "HTTP 401, ошибка Bot API (код 401)"},
		{name: "API error", status: 200, body: `{"ok":false,"error_code":400}`, wantErr: "ошибка Bot API (код 400)"},
		{name: "malformed JSON", status: 200, body: `{`, wantErr: "JSON"},
		{name: "missing result", status: 200, body: `{"ok":true}`, wantErr: "нет данных бота"},
	}
	for _, tt := range tests {
		// range выдаёт индекс и значение; _ отбрасывает индекс. t.Run запускает
		// именованный подтест, а httptest поднимает локальный HTTP-сервер.
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != path {
					t.Error("getMe must use GET and the expected path")
				}
				w.WriteHeader(tt.status)
				if _, err := io.WriteString(w, tt.body); err != nil {
					t.Errorf("write test response: %v", err)
				}
			}))
			defer server.Close()

			got, err := getMe(context.Background(), server.Client(), server.URL+path)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("got error %v, want %q", err, tt.wantErr)
				}
				if strings.Contains(err.Error(), secret) {
					t.Fatal("error exposed the test token")
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("got %+v, %v; want %+v, nil", got, err, tt.want)
			}
		})
	}
}

func TestGetMeTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		// Done возвращает канал. <- ждёт его закрытия при отмене запроса;
		// до этого обработчик намеренно не отправляет ответ.
		<-r.Context().Done()
	}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	const secret = "test-only-token"
	_, err := getMe(ctx, server.Client(), server.URL+"/bot"+secret+"/getMe")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v, want deadline exceeded", err)
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatal("timeout error exposed the test token")
	}
}
