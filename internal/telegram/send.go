package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
	"unicode/utf8"
)

const (
	sendTimeout = 10 * time.Second
	maxTextLen  = 4096
)

type sendMessageRequest struct {
	ChatID int64  `json:"chat_id"`
	Text   string `json:"text"`
}

// SendMessage отправляет обычный текст без parse_mode, чтобы Telegram не разбирал его как разметку.
func SendMessage(ctx context.Context, token string, chatID int64, text string) error {
	return sendMessage(ctx, newHTTPClient(), botEndpoint(token, "sendMessage"), chatID, text)
}

func sendMessage(ctx context.Context, client *http.Client, endpoint string, chatID int64, text string) error {
	if chatID == 0 || text == "" || utf8.RuneCountInString(text) > maxTextLen {
		return fmt.Errorf("Telegram sendMessage: нужен ненулевой chat_id и текст длиной от 1 до %d символов", maxTextLen)
	}
	// Дедлайн ограничивает только отправку; отмена родительского контекста также прерывает запрос.
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()

	body, err := json.Marshal(sendMessageRequest{ChatID: chatID, Text: text})
	if err != nil {
		return fmt.Errorf("Telegram sendMessage: не удалось сформировать JSON-запрос")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("Telegram sendMessage: не удалось создать запрос")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return safeRequestError("sendMessage", err, "сетевая ошибка")
	}
	defer resp.Body.Close()

	var response struct {
		OK        bool `json:"ok"`
		ErrorCode int  `json:"error_code"`
		Result    *struct {
			MessageID *int64 `json:"message_id"`
		} `json:"result"`
	}
	// Не выводим description и тело ответа: для диагностики достаточно статуса и кода.
	decodeErr := json.NewDecoder(resp.Body).Decode(&response)
	if decodeErr != nil && ctx.Err() != nil {
		return safeRequestError("sendMessage", ctx.Err(), "не удалось прочитать ответ")
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		if decodeErr == nil && !response.OK && response.ErrorCode != 0 {
			return fmt.Errorf("Telegram sendMessage: HTTP %d, ошибка Bot API (код %d)", resp.StatusCode, response.ErrorCode)
		}
		return fmt.Errorf("Telegram sendMessage: HTTP %d", resp.StatusCode)
	}
	if decodeErr != nil {
		return fmt.Errorf("Telegram sendMessage: не удалось разобрать JSON-ответ")
	}
	if !response.OK {
		if response.ErrorCode != 0 {
			return fmt.Errorf("Telegram sendMessage: ошибка Bot API (код %d)", response.ErrorCode)
		}
		return fmt.Errorf("Telegram sendMessage: ошибка Bot API (ok: false)")
	}
	// Telegram может вернуть 0 для отложенного сообщения; nil означает, что поля нет.
	if response.Result == nil || response.Result.MessageID == nil || *response.Result.MessageID < 0 {
		return fmt.Errorf("Telegram sendMessage: неверный или отсутствующий result")
	}
	return nil
}
