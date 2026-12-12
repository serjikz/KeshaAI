package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"strings"
	"time"
)

type aiConfig struct {
	BaseURL string
	Model   string
	Timeout time.Duration
}

func loadAIConfig(path string) (aiConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return aiConfig{}, fmt.Errorf("не удалось прочитать конфигурацию: %w", err)
	}

	var raw struct {
		AI struct {
			BaseURL        string `json:"base_url"`
			Model          string `json:"model"`
			TimeoutSeconds int64  `json:"timeout_seconds"`
		} `json:"ai"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&raw); err != nil {
		// Не включаем исходную ошибку декодера: она может содержать часть файла.
		return aiConfig{}, fmt.Errorf("конфигурация: неверный JSON, тип значения или неизвестное поле")
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return aiConfig{}, fmt.Errorf("конфигурация: после JSON-объекта не должно быть других данных")
	}

	baseURL := strings.TrimSpace(raw.AI.BaseURL)
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" ||
		parsed.User != nil || parsed.ForceQuery || parsed.RawQuery != "" || strings.Contains(baseURL, "#") {
		return aiConfig{}, fmt.Errorf("конфигурация: ai.base_url должен быть HTTPS-адресом без учётных данных, query и фрагмента")
	}
	model := strings.TrimSpace(raw.AI.Model)
	if model == "" {
		return aiConfig{}, fmt.Errorf("конфигурация: ai.model не должен быть пустым")
	}
	// time.Duration хранит наносекунды в int64. Проверяем диапазон до умножения.
	const maxTimeoutSeconds = math.MaxInt64 / int64(time.Second)
	if raw.AI.TimeoutSeconds <= 0 || raw.AI.TimeoutSeconds > maxTimeoutSeconds {
		return aiConfig{}, fmt.Errorf("конфигурация: ai.timeout_seconds должен быть положительным целым числом секунд в диапазоне time.Duration")
	}
	return aiConfig{
		BaseURL: baseURL,
		Model:   model,
		Timeout: time.Duration(raw.AI.TimeoutSeconds) * time.Second,
	}, nil
}
