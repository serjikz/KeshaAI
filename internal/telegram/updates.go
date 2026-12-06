// updates.go описывает события Telegram и выполняет один запрос getUpdates.
// Цикл опроса и решение о повторе находятся в poll.go.
package telegram

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"
)

const (
	pollSeconds    = 25
	requestTimeout = 35 * time.Second
)

// Update содержит идентификатор события; Message равен nil у событий другого типа.
type Update struct {
	ID      int64    `json:"update_id"`
	Message *Message `json:"message"`
}

// Message хранит данные сообщения, нужные для обработки и будущего эхо-ответа.
type Message struct {
	Chat Chat   `json:"chat"`
	Text string `json:"text"`
	From *User  `json:"from"` // nil, если Telegram не передал отправителя.
}

// User — отправитель из message.from. Username может быть пустым.
type User struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

// Chat — чат назначения, не пользователь, который отправил сообщение.
type Chat struct {
	ID int64 `json:"id"`
}

type updatesResponse struct {
	OK         bool     `json:"ok"`
	Result     []Update `json:"result"`
	ErrorCode  int      `json:"error_code"`
	Parameters struct {
		RetryAfter int32 `json:"retry_after"`
	} `json:"parameters"`
}

// pollError хранит признак временного сбоя и паузу от Telegram, но не URL и не тело ответа.
type pollError struct {
	err        error
	temporary  bool
	retryAfter time.Duration
}

func (e *pollError) Error() string { return e.err.Error() }

// Unwrap открывает безопасную причину для errors.Is, например истечение дедлайна.
func (e *pollError) Unwrap() error { return e.err }

func getUpdates(ctx context.Context, client *http.Client, endpoint string, offset int64) ([]Update, error) {
	// Дедлайн относится к одному запросу, а не ко всему циклу; есть запас над timeout Telegram.
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	// offset задаёт минимальный ID. Фильтр не убирает события,
	// которые уже стояли в очереди до его изменения.
	query := url.Values{
		"offset":          {strconv.FormatInt(offset, 10)},
		"timeout":         {strconv.Itoa(pollSeconds)},
		"allowed_updates": {`["message"]`},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+query.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("Telegram getUpdates: не удалось создать запрос")
	}
	resp, err := client.Do(req)
	if err != nil {
		// Сетевая ошибка может содержать URL с токеном, поэтому очищаем её.
		return nil, &pollError{err: safeRequestError("getUpdates", err, "сетевая ошибка"), temporary: true}
	}
	defer resp.Body.Close()

	var response updatesResponse
	decodeErr := json.NewDecoder(resp.Body).Decode(&response)
	if ctx.Err() != nil {
		return nil, &pollError{err: safeRequestError("getUpdates", ctx.Err(), "не удалось прочитать ответ"), temporary: true}
	}
	// HTTP-ответ и поле ok описывают разные уровни: даже HTTP 200 может содержать ok: false.
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices || (decodeErr == nil && !response.OK) {
		return nil, updateStatusError(resp.StatusCode, response, decodeErr == nil)
	}
	if errors.Is(decodeErr, io.EOF) || errors.Is(decodeErr, io.ErrUnexpectedEOF) {
		return nil, &pollError{err: fmt.Errorf("Telegram getUpdates: неполный JSON-ответ"), temporary: true}
	}
	// Пустой массив — нормальный результат опроса, а отсутствующий или null — ошибка.
	if decodeErr != nil || response.Result == nil {
		return nil, fmt.Errorf("Telegram getUpdates: неверный JSON-ответ или отсутствует result")
	}
	// Верхняя граница защищает update_id + 1 от переполнения.
	for _, update := range response.Result {
		if update.ID <= 0 || update.ID == math.MaxInt64 {
			return nil, fmt.Errorf("Telegram getUpdates: неверный update_id")
		}
	}
	// Сначала младшие ID: продвижение offset не должно пропустить событие из пачки.
	slices.SortFunc(response.Result, func(a, b Update) int { return cmp.Compare(a.ID, b.ID) })
	return response.Result, nil
}

func updateStatusError(status int, response updatesResponse, decoded bool) error {
	// При HTTP 2xx решение о повторе принимает код Bot API; иначе — HTTP-статус.
	code := status
	err := fmt.Errorf("Telegram getUpdates: HTTP %d", status)
	if decoded && !response.OK {
		err = fmt.Errorf("Telegram getUpdates: HTTP %d, ошибка Bot API (код %d)", status, response.ErrorCode)
		if status >= 200 && status < 300 {
			code = response.ErrorCode
		}
	}
	failure := &pollError{err: err, temporary: code == 429 || (code >= 500 && code <= 599)}
	if code == 429 && decoded && response.Parameters.RetryAfter > 0 {
		failure.retryAfter = time.Duration(response.Parameters.RetryAfter) * time.Second
	}
	return failure
}
