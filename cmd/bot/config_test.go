package main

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

func TestLoadAIConfig(t *testing.T) {
	const baseURL = "https://api.proxyapi.ru/v1"
	const model = "openai/gpt-5-mini"
	configJSON := func(url, model, timeout string) string {
		return fmt.Sprintf(`{"ai":{"base_url":%q,"model":%q,"timeout_seconds":%s}}`, url, model, timeout)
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
			got, err := loadAIConfig(path)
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
			want := aiConfig{BaseURL: baseURL, Model: model, Timeout: 30 * time.Second}
			if got != want {
				t.Errorf("конфигурация = %+v, ожидалась %+v", got, want)
			}
		})
	}
}

func TestLoadAIConfigMissingFile(t *testing.T) {
	_, err := loadAIConfig(filepath.Join(t.TempDir(), "config.json"))
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ошибка = %v, ожидалась ошибка отсутствия файла", err)
	}
}
