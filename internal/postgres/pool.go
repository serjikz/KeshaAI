package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const ConnectTimeout = 5 * time.Second

func NewPool(ctx context.Context, dsn, password string) (*pgxpool.Pool, error) {
	poolConfig, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("не удалось разобрать postgres.dsn")
	}
	// Пароль передаём драйверу отдельно, поэтому его не нужно экранировать в URL.
	poolConfig.ConnConfig.Password = password
	poolConfig.ConnConfig.ConnectTimeout = ConnectTimeout
	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("не удалось создать пул PostgreSQL: %w", err)
	}
	return pool, nil
}
