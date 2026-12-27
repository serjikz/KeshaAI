package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) GetOrCreateUser(ctx context.Context, telegramID int64) (int64, error) {
	if telegramID <= 0 {
		return 0, fmt.Errorf("неверный идентификатор пользователя Telegram")
	}
	// Дедлайн относится ко всему поиску и возможному созданию пользователя.
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	const selectUser = `SELECT id FROM users WHERE telegram_id = $1`
	var id int64
	err := s.pool.QueryRow(ctx, selectUser, telegramID).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("не удалось найти пользователя: %w", err)
	}

	const insertUser = `
		INSERT INTO users (telegram_id) VALUES ($1)
		ON CONFLICT (telegram_id) DO NOTHING
		RETURNING id`
	err = s.pool.QueryRow(ctx, insertUser, telegramID).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("не удалось создать пользователя: %w", err)
	}

	// Если параллельный запрос создал пользователя, INSERT не вернёт строку.
	if err := s.pool.QueryRow(ctx, selectUser, telegramID).Scan(&id); err != nil {
		return 0, fmt.Errorf("не удалось получить ID созданного пользователя: %w", err)
	}
	return id, nil
}
