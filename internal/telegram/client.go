package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
)

// Bot — поля профиля, которые нужны для вывода getMe.
// Поля с заглавной буквы доступны из других пакетов. Теги json связывают
// имена этих полей с ключами ответа, например FirstName с first_name.
type Bot struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	Username  string `json:"username"`
}

// Имя типа со строчной буквы делает его внутренним для пакета. Result —
// указатель: nil позволяет отличить отсутствующий результат от структуры.
type getMeResponse struct {
	OK        bool `json:"ok"`
	Result    *Bot `json:"result"`
	ErrorCode int  `json:"error_code"`
}

// GetMe запрашивает профиль бота у Telegram Bot API.
func GetMe(ctx context.Context, token string) (Bot, error) {
	return getMe(ctx, newHTTPClient(), botEndpoint(token, "getMe"))
}

func newHTTPClient() *http.Client {
	// & перед структурным литералом даёт указатель на клиент. Не следуем
	// редиректам: URL содержит токен, и запрос должен остаться у Telegram.
	return &http.Client{
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func botEndpoint(token, method string) string {
	return "https://api.telegram.org/bot" + url.PathEscape(token) + "/" + method
}

// getMe отделяет обработку запроса от выбора URL: тест передаёт сюда
// локальный сервер и проверяет тот же код без обращения к Telegram.
func getMe(ctx context.Context, client *http.Client, endpoint string) (Bot, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Bot{}, fmt.Errorf("Telegram getMe: не удалось создать запрос")
	}
	// Ответ HTTP 401 или 500 сам по себе не считается ошибкой client.Do.
	// Если ответ получен, тело нужно закрыть при любом выходе из функции.
	resp, err := client.Do(req)
	if err != nil {
		return Bot{}, safeRequestError("getMe", err, "сетевая ошибка")
	}
	defer resp.Body.Close()

	// var создаёт структуру с нулевыми значениями. Передаём её адрес в Decode,
	// чтобы декодер мог записать поля. HTTP-статус и ok в JSON проверяются отдельно.
	var response getMeResponse
	decodeErr := json.NewDecoder(resp.Body).Decode(&response)
	if errors.Is(decodeErr, context.DeadlineExceeded) || errors.Is(decodeErr, context.Canceled) {
		return Bot{}, safeRequestError("getMe", decodeErr, "не удалось прочитать ответ")
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		if decodeErr == nil && !response.OK && response.ErrorCode != 0 {
			return Bot{}, fmt.Errorf("Telegram getMe: HTTP %d, ошибка Bot API (код %d)", resp.StatusCode, response.ErrorCode)
		}
		return Bot{}, fmt.Errorf("Telegram getMe: HTTP %d", resp.StatusCode)
	}
	if decodeErr != nil {
		return Bot{}, fmt.Errorf("Telegram getMe: не удалось разобрать JSON-ответ")
	}
	if !response.OK {
		if response.ErrorCode != 0 {
			return Bot{}, fmt.Errorf("Telegram getMe: ошибка Bot API (код %d)", response.ErrorCode)
		}
		return Bot{}, fmt.Errorf("Telegram getMe: ошибка Bot API (ok: false)")
	}
	if response.Result == nil || response.Result.ID == 0 {
		return Bot{}, fmt.Errorf("Telegram getMe: в результате нет данных бота")
	}
	// * разыменовывает указатель: возвращаем структуру по значению и nil вместо ошибки.
	return *response.Result, nil
}

// safeRequestError не возвращает исходную сетевую ошибку: она может содержать
// URL с токеном. %w оборачивает только безопасную стандартную ошибку,
// чтобы вызывающий код мог распознать её через errors.Is.
func safeRequestError(method string, err error, fallback string) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("Telegram %s: превышен таймаут запроса: %w", method, context.DeadlineExceeded)
	case errors.Is(err, context.Canceled):
		return fmt.Errorf("Telegram %s: запрос отменён: %w", method, context.Canceled)
	default:
		return fmt.Errorf("Telegram %s: %s", method, fallback)
	}
}
