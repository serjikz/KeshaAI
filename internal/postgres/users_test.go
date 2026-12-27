package postgres

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestGetOrCreateUser(t *testing.T) {
	dsn := os.Getenv("KeshaAITestDatabaseDSN")
	if dsn == "" {
		t.Skip("для проверки пользователей требуется отдельная тестовая БД")
	}
	password := os.Getenv("KeshaAITestDatabasePassword")
	if password == "" {
		t.Fatal("не задан KeshaAITestDatabasePassword")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := NewPool(ctx, dsn, password)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	// Проверяем фактическую БД и роль до первого INSERT.
	var database, role string
	if err := pool.QueryRow(ctx, "SELECT current_database(), current_user").Scan(&database, &role); err != nil {
		t.Fatal(err)
	}
	if database != "kesha_test" || role != "kesha_app" {
		t.Fatal("тест требует отдельную БД kesha_test и роль kesha_app")
	}
	store := NewStore(pool)
	telegramID := time.Now().UnixNano()
	firstID, err := store.GetOrCreateUser(ctx, telegramID)
	if err != nil || firstID <= 0 {
		t.Fatalf("создание пользователя: id=%d, ошибка=%v", firstID, err)
	}
	secondID, err := store.GetOrCreateUser(ctx, telegramID)
	if err != nil || secondID != firstID {
		t.Fatalf("повторный поиск: id=%d, ошибка=%v; ожидался id=%d", secondID, err, firstID)
	}

	// Имитируем два запроса для нового пользователя с одинаковым Telegram ID.
	type result struct {
		id  int64
		err error
	}
	start := make(chan struct{})
	results := make(chan result, 2)
	for range 2 {
		go func() {
			<-start
			id, err := store.GetOrCreateUser(ctx, telegramID+1)
			results <- result{id: id, err: err}
		}()
	}
	close(start)
	a, b := <-results, <-results
	if a.err != nil || b.err != nil || a.id <= 0 || a.id != b.id || a.id == firstID {
		t.Fatalf("одновременное создание: id=%d и %d, ошибки=%v и %v", a.id, b.id, a.err, b.err)
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM users WHERE telegram_id IN ($1, $2)", telegramID, telegramID+1).Scan(&count); err != nil || count != 2 {
		t.Fatalf("ожидались две записи, получено %d, ошибка=%v", count, err)
	}
}
