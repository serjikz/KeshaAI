package main

import (
	"strings"
	"testing"
)

func TestRunRequiresSecrets(t *testing.T) {
	const fakeSecret = "test-only-secret"
	for _, tt := range []struct {
		missing, token, key string
	}{
		{missing: "KeshaAITelegramToken", token: " ", key: fakeSecret},
		{missing: "ProxyAPIKey", token: fakeSecret, key: " \t"},
	} {
		t.Run(tt.missing, func(t *testing.T) {
			t.Setenv("KeshaAITelegramToken", tt.token)
			t.Setenv("ProxyAPIKey", tt.key)
			err := run()
			if err == nil || !strings.Contains(err.Error(), tt.missing) || strings.Contains(err.Error(), fakeSecret) {
				t.Fatalf("ожидалась ошибка о пустой переменной %s без значения секрета; получено: %v", tt.missing, err)
			}
		})
	}
}
