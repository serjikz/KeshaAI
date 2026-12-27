//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"
)

func TestGetOrCreateUser(t *testing.T) {
	// Подготовка контейнера, миграций и проверка роли имеют собственные таймауты.
	pool := newTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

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
