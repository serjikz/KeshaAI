package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadConfig(t *testing.T) {
	const baseURL = "https://api.proxyapi.ru/v1"
	const model = "openai/gpt-5-mini"
	const dsn = "postgres://kesha_app@127.0.0.1:5432/kesha_ai?sslmode=disable"
	configJSON := func(url, model, timeout string) string {
		return fmt.Sprintf(`{"ai":{"base_url":%q,"model":%q,"timeout_seconds":%s},"postgres":{"dsn":%q}}`, url, model, timeout, dsn)
	}
	validJSON := configJSON(baseURL, model, "30")
	for _, tt := range []struct {
		name    string
		body    string
		wantErr string
	}{
		{name: "valid config", body: validJSON + "\n"},
		{name: "broken JSON", body: `{"ai":`, wantErr: "неверный JSON"},
		{name: "trailing JSON", body: validJSON + `{}`, wantErr: "после JSON-объекта"},
		{name: "unknown field", body: `{"ai":{"api_key":"test-only-not-a-key"}}`, wantErr: "неизвестное поле"},
		{name: "malformed URL", body: configJSON("https://%zz", model, "30"), wantErr: "ai.base_url"},
		{name: "insecure URL", body: configJSON("http://api.proxyapi.ru/v1", model, "30"), wantErr: "ai.base_url"},
		{name: "URL without host", body: configJSON("https:///v1", model, "30"), wantErr: "ai.base_url"},
		{name: "URL with credentials", body: configJSON("https://user:test-only-not-a-key@api.proxyapi.ru/v1", model, "30"), wantErr: "ai.base_url"},
		{name: "URL with query", body: configJSON(baseURL+"?a=b", model, "30"), wantErr: "ai.base_url"},
		{name: "URL with fragment", body: configJSON(baseURL+"#fragment", model, "30"), wantErr: "ai.base_url"},
		{name: "blank model", body: configJSON(baseURL, " \t", "30"), wantErr: "ai.model"},
		{name: "missing timeout", body: fmt.Sprintf(`{"ai":{"base_url":%q,"model":%q}}`, baseURL, model), wantErr: "ai.timeout_seconds"},
		{name: "zero timeout", body: configJSON(baseURL, model, "0"), wantErr: "ai.timeout_seconds"},
		{name: "negative timeout", body: configJSON(baseURL, model, "-1"), wantErr: "ai.timeout_seconds"},
		{name: "fractional timeout", body: configJSON(baseURL, model, "1.5"), wantErr: "тип значения"},
		{name: "duration overflow", body: configJSON(baseURL, model, "9223372037"), wantErr: "ai.timeout_seconds"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(tt.body), 0600); err != nil {
				t.Fatal(err)
			}
			got, err := Load(path)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("ошибка = %v, ожидалась ошибка с %q", err, tt.wantErr)
				}
				if strings.Contains(err.Error(), "test-only-not-a-key") {
					t.Fatal("ошибка раскрывает содержимое конфигурации")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := Config{AI: AIConfig{BaseURL: baseURL, Model: model, Timeout: 30 * time.Second}, Postgres: PostgresConfig{DSN: dsn}}
			if got != want {
				t.Errorf("конфигурация = %+v, ожидалась %+v", got, want)
			}
		})
	}
}

func TestLoadConfigMissingFile(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "config.json"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ошибка = %v, ожидалась ошибка отсутствия файла", err)
	}
}

func TestLoadPostgres(t *testing.T) {
	const dsn = "postgres://kesha_app@127.0.0.1:5432/kesha_ai?sslmode=disable"
	for _, tt := range []struct {
		name, body, wantErr string
	}{
		{name: "valid DSN", body: fmt.Sprintf(`{"postgres":{"dsn":%q}}`, dsn)},
		{name: "missing DSN", body: `{}`, wantErr: "postgres.dsn"},
		{name: "missing database", body: `{"postgres":{"dsn":"postgres://kesha_app@localhost"}}`, wantErr: "postgres.dsn"},
		{name: "missing role", body: `{"postgres":{"dsn":"postgres://localhost/kesha_ai"}}`, wantErr: "postgres.dsn"},
		{name: "password in URL", body: `{"postgres":{"dsn":"postgres://kesha_app:test-only-secret@localhost/kesha_ai"}}`, wantErr: "пароль"},
		{name: "password in query", body: `{"postgres":{"dsn":"postgres://kesha_app@localhost/kesha_ai?password=test-only-secret"}}`, wantErr: "пароль"},
		{name: "password field", body: `{"postgres":{"dsn":"postgres://kesha_app@localhost/kesha_ai","password":"test-only-secret"}}`, wantErr: "неизвестное поле"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(tt.body), 0600); err != nil {
				t.Fatal(err)
			}
			got, err := LoadPostgres(path)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) || strings.Contains(err.Error(), "test-only-secret") {
					t.Fatalf("ожидалась безопасная ошибка с %q, получено: %v", tt.wantErr, err)
				}
				return
			}
			if err != nil || got.DSN != dsn {
				t.Fatalf("не удалось прочитать DSN: %v", err)
			}
		})
	}
}

func TestPostgresPassword(t *testing.T) {
	t.Setenv(PostgresPasswordEnv, " ")
	if _, err := PostgresPassword(); err == nil || !strings.Contains(err.Error(), PostgresPasswordEnv) {
		t.Fatal("ожидалась ошибка о пустой переменной")
	}
	const password = " test-only:password@ "
	t.Setenv(PostgresPasswordEnv, password)
	if got, err := PostgresPassword(); err != nil || got != password {
		t.Fatal("пароль должен передаваться без изменения")
	}
}
