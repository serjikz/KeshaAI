package config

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

const PostgresPasswordEnv = "KeshaAIDataBaseAppPassword"

type AIConfig struct {
	BaseURL string
	Model   string
	Timeout time.Duration
}

type PostgresConfig struct {
	DSN string `json:"dsn"`
}

type Config struct {
	AI       AIConfig
	Postgres PostgresConfig
}

type rawAIConfig struct {
	BaseURL        string `json:"base_url"`
	Model          string `json:"model"`
	TimeoutSeconds int64  `json:"timeout_seconds"`
}

type rawConfig struct {
	AI       rawAIConfig    `json:"ai"`
	Postgres PostgresConfig `json:"postgres"`
}

func readConfig(path string) (rawConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return rawConfig{}, fmt.Errorf("не удалось прочитать конфигурацию: %w", err)
	}

	var raw rawConfig
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&raw); err != nil {
		// Не включаем исходную ошибку декодера: она может содержать часть файла.
		return rawConfig{}, fmt.Errorf("конфигурация: неверный JSON, тип значения или неизвестное поле")
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return rawConfig{}, fmt.Errorf("конфигурация: после JSON-объекта не должно быть других данных")
	}
	return raw, nil
}

func validateAI(raw rawAIConfig) (AIConfig, error) {
	baseURL := strings.TrimSpace(raw.BaseURL)
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" ||
		parsed.User != nil || parsed.ForceQuery || parsed.RawQuery != "" || strings.Contains(baseURL, "#") {
		return AIConfig{}, fmt.Errorf("конфигурация: ai.base_url должен быть HTTPS-адресом без учётных данных, query и фрагмента")
	}
	model := strings.TrimSpace(raw.Model)
	if model == "" {
		return AIConfig{}, fmt.Errorf("конфигурация: ai.model не должен быть пустым")
	}
	// time.Duration хранит наносекунды в int64. Проверяем диапазон до умножения.
	const maxTimeoutSeconds = math.MaxInt64 / int64(time.Second)
	if raw.TimeoutSeconds <= 0 || raw.TimeoutSeconds > maxTimeoutSeconds {
		return AIConfig{}, fmt.Errorf("конфигурация: ai.timeout_seconds должен быть положительным целым числом секунд в диапазоне time.Duration")
	}
	return AIConfig{
		BaseURL: baseURL,
		Model:   model,
		Timeout: time.Duration(raw.TimeoutSeconds) * time.Second,
	}, nil
}

func validatePostgres(raw PostgresConfig) (PostgresConfig, error) {
	dsn := strings.TrimSpace(raw.DSN)
	parsed, err := url.Parse(dsn)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") ||
		parsed.Hostname() == "" || parsed.User == nil || parsed.User.Username() == "" ||
		parsed.Path == "" || parsed.Path == "/" || strings.Contains(dsn, "#") {
		return PostgresConfig{}, fmt.Errorf("конфигурация: postgres.dsn должен содержать URL PostgreSQL с ролью, хостом и именем базы")
	}
	// Пароль запрещён и в userinfo URL, и в параметрах запроса.
	if _, hasPassword := parsed.User.Password(); hasPassword {
		return PostgresConfig{}, fmt.Errorf("конфигурация: postgres.dsn не должен содержать пароль")
	}
	params, err := url.ParseQuery(parsed.RawQuery)
	if err != nil {
		return PostgresConfig{}, fmt.Errorf("конфигурация: неверные параметры postgres.dsn")
	}
	for key := range params {
		if strings.EqualFold(key, "password") || strings.EqualFold(key, "sslpassword") {
			return PostgresConfig{}, fmt.Errorf("конфигурация: postgres.dsn не должен содержать пароль")
		}
	}
	return PostgresConfig{DSN: dsn}, nil
}

func Load(path string) (Config, error) {
	raw, err := readConfig(path)
	if err != nil {
		return Config{}, err
	}
	ai, err := validateAI(raw.AI)
	if err != nil {
		return Config{}, err
	}
	postgres, err := validatePostgres(raw.Postgres)
	if err != nil {
		return Config{}, err
	}
	return Config{AI: ai, Postgres: postgres}, nil
}

// LoadPostgres позволяет диагностировать базу независимо от настроек AI.
func LoadPostgres(path string) (PostgresConfig, error) {
	raw, err := readConfig(path)
	if err != nil {
		return PostgresConfig{}, err
	}
	return validatePostgres(raw.Postgres)
}

func PostgresPassword() (string, error) {
	password := os.Getenv(PostgresPasswordEnv)
	if strings.TrimSpace(password) == "" {
		return "", fmt.Errorf("переменная окружения %s не задана или пуста", PostgresPasswordEnv)
	}
	return password, nil
}
