package main

import (
	"context"
	"fmt"
	"log"
	"strings"
	"unicode/utf8"

	"KeshaAI/internal/telegram"
)

const (
	telegramTextLimit = 4096
	truncationNote    = "\n\n[Ответ сокращён.]"
	aiUnavailable     = "Не удалось получить ответ модели. Попробуйте ещё раз позже."
	logPreviewLimit   = 160
)

// AIProvider описывает только то, что нужно обработчику для ответа.
type AIProvider interface {
	Reply(ctx context.Context, text string) (string, error)
}

// UserStore предоставляет обработчику только операцию, нужную для регистрации.
type UserStore interface {
	GetOrCreateUser(ctx context.Context, telegramID int64) (int64, error)
}

type messageLogger struct {
	logger *log.Logger
	model  string
	redact *strings.Replacer
}

func (l messageLogger) preview(text string) string {
	// Скрываем известные секреты до обрезки: иначе в лог мог бы попасть кусок ключа.
	text = strings.TrimSpace(l.redact.Replace(text))
	if utf8.RuneCountInString(text) > logPreviewLimit {
		return string([]rune(text)[:logPreviewLimit-1]) + "…"
	}
	return text
}

func replyToUpdate(ctx context.Context, update telegram.Update, users UserStore, provider AIProvider,
	send func(context.Context, int64, string) error, logs messageLogger) error {
	msg := update.Message
	if msg == nil || strings.TrimSpace(msg.Text) == "" {
		return nil // Намеренный пропуск тоже продвигает offset.
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if msg.From != nil && msg.From.ID > 0 {
		// После успешного сохранения пользователя можно обращаться к модели.
		_, err := users.GetOrCreateUser(ctx, msg.From.ID)
		if stopErr := ctx.Err(); stopErr != nil {
			return stopErr
		}
		if err != nil {
			return fmt.Errorf("update_id=%d: не удалось получить пользователя: %w", update.ID, err)
		}
	}
	sender := "неизвестен"
	if msg.From != nil {
		sender = fmt.Sprintf("user_id=%d", msg.From.ID)
		if msg.From.Username != "" {
			sender += " @" + logs.preview(msg.From.Username)
		}
	}
	model := logs.preview(logs.model)
	// %q экранирует переносы и управляющие символы, сохраняя одну строку лога.
	logs.logger.Printf("update_id=%d chat_id=%d sender=%q model=%q вопрос=%q",
		update.ID, msg.Chat.ID, sender, model, logs.preview(msg.Text))
	answer, err := provider.Reply(ctx, msg.Text)
	// Смотрим на родительский контекст: дедлайн отдельного AI-запроса
	// не останавливает опрос, а Ctrl+C отменяет и запрос, и отправку.
	if stopErr := ctx.Err(); stopErr != nil {
		return stopErr
	}
	if err != nil {
		// ProxyAPIClient возвращает безопасную диагностику без содержимого запроса и ответа.
		logs.logger.Printf("update_id=%d model=%q ошибка модели: %q", update.ID, model, logs.preview(err.Error()))
		answer = aiUnavailable
	} else {
		logs.logger.Printf("update_id=%d model=%q ответ=%q", update.ID, model, logs.preview(answer))
	}
	if err := send(ctx, msg.Chat.ID, limitTelegramText(answer)); err != nil {
		return fmt.Errorf("update_id=%d: %w", update.ID, err)
	}
	return nil
}

func limitTelegramText(text string) string {
	if utf8.RuneCountInString(text) <= telegramTextLimit {
		return text
	}
	// Считаем руны, как SendMessage, и режем на границе UTF-8, а не посреди символа.
	remaining := telegramTextLimit - utf8.RuneCountInString(truncationNote)
	for byteOffset := range text {
		if remaining == 0 {
			return text[:byteOffset] + truncationNote
		}
		remaining--
	}
	return text
}
