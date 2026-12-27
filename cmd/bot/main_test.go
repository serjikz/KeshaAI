package main

import (
	"strings"
	"testing"
)

func TestRunRequiresSecrets(t *testing.T) {
	const fakeSecret = "test-only-secret"
	for _, tt := range []struct {
		missing, token, key, dbPassword string
	}{
		{missing: "KeshaAITelegramToken", token: " ", key: fakeSecret, dbPassword: fakeSecret},
		{missing: "ProxyAPIKey", token: fakeSecret, key: " \t", dbPassword: fakeSecret},
		{missing: "KeshaAIDataBaseAppPassword", token: fakeSecret, key: fakeSecret, dbPassword: " "},
	} {
		t.Run(tt.missing, func(t *testing.T) {
			t.Setenv("KeshaAITelegramToken", tt.token)
			t.Setenv("ProxyAPIKey", tt.key)
			t.Setenv("KeshaAIDataBaseAppPassword", tt.dbPassword)
			err := run()
			if err == nil || !strings.Contains(err.Error(), tt.missing) || strings.Contains(err.Error(), fakeSecret) {
				t.Fatalf("ожидалась ошибка о пустой переменной %s без значения секрета; получено: %v", tt.missing, err)
			}
		})
	}
}
