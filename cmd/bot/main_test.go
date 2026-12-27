package main

import (
	"strings"
	"testing"
)

func TestRunRequiresSecrets(t *testing.T) {
	const fakeSecret = "test-only-secret"
	for _, tt := range []struct {
		missing, token, key, dsn string
	}{
		{missing: "KeshaAITelegramToken", token: " ", key: fakeSecret, dsn: fakeSecret},
		{missing: "ProxyAPIKey", token: fakeSecret, key: " \t", dsn: fakeSecret},
		{missing: "DATABASE_URL", token: fakeSecret, key: fakeSecret, dsn: " "},
	} {
		t.Run(tt.missing, func(t *testing.T) {
			t.Setenv("KeshaAITelegramToken", tt.token)
			t.Setenv("ProxyAPIKey", tt.key)
			t.Setenv("DATABASE_URL", tt.dsn)
			err := run()
			if err == nil || !strings.Contains(err.Error(), tt.missing) || strings.Contains(err.Error(), fakeSecret) {
				t.Fatalf("ожидалась ошибка о пустой переменной %s без значения секрета; получено: %v", tt.missing, err)
			}
		})
	}
}
