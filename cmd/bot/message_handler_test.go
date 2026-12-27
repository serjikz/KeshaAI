package main

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"testing"
	"unicode/utf8"

	"KeshaAI/internal/telegram"
)

// Именованный тип функции с методом Reply позволяет подменить провайдер без сети.
type replyFunc func(context.Context, string) (string, error)

func (f replyFunc) Reply(ctx context.Context, text string) (string, error) {
	return f(ctx, text)
}

type userStoreFunc func(context.Context, int64) (int64, error)

func (f userStoreFunc) GetOrCreateUser(ctx context.Context, telegramID int64) (int64, error) {
	return f(ctx, telegramID)
}

func TestReplyToUpdate(t *testing.T) {
	const chatID = -5000000000
	const prompt = "  Привет, *мир*!\n🙂  "
	const reply = "Ответ модели"
	const model = "openai/test-model"
	msg := &telegram.Message{Chat: telegram.Chat{ID: chatID}, From: &telegram.User{ID: 17, Username: "tester"}, Text: prompt}
	unknownSender := &telegram.Message{Chat: telegram.Chat{ID: chatID}, Text: prompt}
	aiErr := errors.New("ProxyAPI: HTTP 502")
	sendErr := errors.New("ошибка отправки")
	storeErr := errors.New("ошибка PostgreSQL")
	for _, tt := range []struct {
		name                                      string
		message                                   *telegram.Message
		userErr, providerErr, sendErr, wantErr    error
		cancelBefore, cancelDuring, cancelInStore bool
		wantReply                                 string
		wantCalls, wantUsers                      int
	}{
		{name: "unsupported update"},
		{name: "non-text message", message: &telegram.Message{}},
		{name: "whitespace only", message: &telegram.Message{Text: " \t\n"}},
		{name: "AI reply to source chat", message: msg, wantReply: reply, wantCalls: 1, wantUsers: 1},
		{name: "unknown sender", message: unknownSender, wantReply: reply, wantCalls: 1},
		{name: "database failure stops before AI", message: msg, userErr: storeErr, wantErr: storeErr, wantUsers: 1},
		{name: "shutdown during user lookup", message: msg, cancelInStore: true, wantErr: context.Canceled, wantUsers: 1},
		{name: "API failure", message: msg, providerErr: aiErr, wantReply: aiUnavailable, wantCalls: 1, wantUsers: 1},
		{name: "AI timeout does not stop polling", message: msg, providerErr: context.DeadlineExceeded, wantReply: aiUnavailable, wantCalls: 1, wantUsers: 1},
		{name: "already canceled", message: msg, cancelBefore: true, wantErr: context.Canceled},
		{name: "shutdown after AI error", message: msg, cancelDuring: true, providerErr: aiErr, wantErr: context.Canceled, wantCalls: 1, wantUsers: 1},
		{name: "shutdown after AI success", message: msg, cancelDuring: true, wantErr: context.Canceled, wantCalls: 1, wantUsers: 1},
		{name: "send error without retry", message: msg, sendErr: sendErr, wantErr: sendErr, wantReply: reply, wantCalls: 1, wantUsers: 1},
		{name: "fallback send error without retry", message: msg, providerErr: aiErr, sendErr: sendErr, wantErr: sendErr, wantReply: aiUnavailable, wantCalls: 1, wantUsers: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tt.cancelBefore {
				cancel()
			}
			var userCalls, providerCalls, sends int
			var output bytes.Buffer
			users := userStoreFunc(func(gotCtx context.Context, telegramID int64) (int64, error) {
				userCalls++
				if gotCtx != ctx || tt.message == nil || tt.message.From == nil || telegramID != tt.message.From.ID {
					t.Error("хранилище должно получить родительский контекст и ID отправителя")
				}
				if tt.cancelInStore {
					cancel()
				}
				return 100, tt.userErr
			})
			provider := replyFunc(func(gotCtx context.Context, text string) (string, error) {
				providerCalls++
				if userCalls != tt.wantUsers {
					t.Error("пользователь должен быть обработан до запроса к модели")
				}
				if gotCtx != ctx || text != prompt {
					t.Error("провайдер должен получить родительский контекст и исходный текст")
				}
				if tt.cancelDuring {
					cancel()
				}
				return reply, tt.providerErr
			})
			err := replyToUpdate(ctx, telegram.Update{ID: 42, Message: tt.message}, users, provider,
				func(gotCtx context.Context, id int64, body string) error {
					sends++
					if gotCtx != ctx || id != chatID || body != tt.wantReply {
						t.Errorf("отправка в чат %d: %q; ожидался чат %d и ответ %q", id, body, chatID, tt.wantReply)
					}
					return tt.sendErr
				}, messageLogger{logger: log.New(&output, "", 0), model: model, redact: strings.NewReplacer()})
			wantSends := 0
			if tt.wantReply != "" {
				wantSends = 1
			}
			if userCalls != tt.wantUsers || providerCalls != tt.wantCalls || sends != wantSends || !errors.Is(err, tt.wantErr) {
				t.Fatalf("вызовы БД=%d, AI=%d, отправки=%d, ошибка=%v; ожидалось %d, %d, %d, %v",
					userCalls, providerCalls, sends, err, tt.wantUsers, tt.wantCalls, wantSends, tt.wantErr)
			}
			logged := output.String()
			if tt.wantCalls == 0 {
				if logged != "" {
					t.Fatalf("пропущенное сообщение не должно логироваться: %q", logged)
				}
				return
			}
			sender := "неизвестен"
			if tt.message.From != nil {
				sender = "user_id=17 @tester"
			}
			wantLog := `update_id=42 chat_id=-5000000000 sender="` + sender + `" model="openai/test-model" вопрос="Привет, *мир*!\n🙂"` + "\n"
			if !tt.cancelDuring {
				if tt.providerErr != nil {
					wantLog += "update_id=42 model=\"openai/test-model\" ошибка модели: \"" + tt.providerErr.Error() + "\"\n"
				} else {
					wantLog += `update_id=42 model="openai/test-model" ответ="Ответ модели"` + "\n"
				}
			}
			if logged != wantLog {
				t.Fatalf("лог = %q, ожидался %q", logged, wantLog)
			}
		})
	}
}

func TestMessageLogPreview(t *testing.T) {
	const key = "test-only-ai-key"
	const token = "test-only-telegram-token"
	logs := messageLogger{redact: strings.NewReplacer(key, "[скрыто]", token, "[скрыто]")}
	exact := strings.Repeat("🙂", 160)
	for _, tt := range []struct{ text, want string }{
		{text: "  " + key + " " + token + "  ", want: "[скрыто] [скрыто]"},
		{text: exact, want: exact},
		{text: exact + "я", want: strings.Repeat("🙂", 159) + "…"},
		{text: strings.Repeat("я", 155) + key, want: strings.Repeat("я", 155) + "[скр…"},
	} {
		if got := logs.preview(tt.text); got != tt.want {
			t.Errorf("превью = %q, ожидалось %q", got, tt.want)
		}
	}
}

func TestLimitTelegramText(t *testing.T) {
	for _, symbol := range []string{"я", "🙂"} {
		t.Run(symbol, func(t *testing.T) {
			exact := strings.Repeat(symbol, 4096)
			if got := limitTelegramText(exact); got != exact {
				t.Error("текст ровно на границе должен остаться без изменений")
			}
			got := limitTelegramText(exact + symbol)
			if !utf8.ValidString(got) || utf8.RuneCountInString(got) != 4096 || !strings.HasSuffix(got, truncationNote) {
				t.Fatal("сокращённый текст должен быть валидным UTF-8, уложиться в лимит и заканчиваться пометкой")
			}
		})
	}
}
