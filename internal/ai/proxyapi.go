package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const maxResponseBytes = 1 << 20

// ProxyAPIClient получает текстовые ответы через OpenAI-compatible API.
type ProxyAPIClient struct {
	httpClient *http.Client
	endpoint   string
	model      string
	apiKey     string
	timeout    time.Duration
}

// NewProxyAPIClient принимает уже проверенные настройки и ключ из окружения.
func NewProxyAPIClient(baseURL, model, apiKey string, timeout time.Duration) *ProxyAPIClient {
	return &ProxyAPIClient{
		httpClient: &http.Client{
			// Не отправляем ключ или текст пользователя на адрес из редиректа.
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		endpoint: strings.TrimRight(baseURL, "/") + "/chat/completions",
		model:    model,
		apiKey:   apiKey,
		timeout:  timeout,
	}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
}

type chatResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
	Error *struct{} `json:"error"`
}

// Reply отправляет один запрос без истории и возвращает текст первого ответа.
func (c *ProxyAPIClient) Reply(ctx context.Context, text string) (string, error) {
	// Дедлайн действует и во время чтения тела. Отмена родителя (Ctrl+C)
	// тоже прерывает запрос, а cancel освобождает таймер при раннем выходе.
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	payload, err := json.Marshal(chatRequest{
		Model:    c.model,
		Messages: []chatMessage{{Role: "user", Content: text}},
	})
	if err != nil {
		return "", fmt.Errorf("ProxyAPI: не удалось сформировать JSON-запрос")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("ProxyAPI: не удалось создать запрос")
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", safeRequestError(ctx, "сетевая ошибка")
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("ProxyAPI: HTTP %d", resp.StatusCode)
	}
	// Читаем на байт больше лимита, чтобы отличить превышение от точного совпадения.
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return "", safeRequestError(ctx, "не удалось прочитать ответ")
	}
	if len(body) > maxResponseBytes {
		return "", fmt.Errorf("ProxyAPI: ответ превышает лимит размера")
	}
	var response chatResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return "", fmt.Errorf("ProxyAPI: не удалось разобрать JSON-ответ")
	}
	if response.Error != nil {
		return "", fmt.Errorf("ProxyAPI: ошибка API")
	}
	if len(response.Choices) == 0 || strings.TrimSpace(response.Choices[0].Message.Content) == "" {
		return "", fmt.Errorf("ProxyAPI: в ответе нет текста")
	}
	return response.Choices[0].Message.Content, nil
}

func safeRequestError(ctx context.Context, fallback string) error {
	// Сохраняем только безопасную причину из контекста для проверки через errors.Is.
	// Сырые ошибки HTTP и тела ответов могут содержать данные запроса.
	switch ctx.Err() {
	case context.DeadlineExceeded:
		return fmt.Errorf("ProxyAPI: превышен таймаут запроса: %w", context.DeadlineExceeded)
	case context.Canceled:
		return fmt.Errorf("ProxyAPI: запрос отменён: %w", context.Canceled)
	default:
		return fmt.Errorf("ProxyAPI: %s", fallback)
	}
}
