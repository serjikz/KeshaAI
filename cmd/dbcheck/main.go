package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return fmt.Errorf("переменная окружения DATABASE_URL не задана или пуста")
	}

	// Один контекст ограничивает время подключения и обоих запросов.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		// Ошибка разбора DSN может содержать учётные данные.
		return fmt.Errorf("не удалось создать пул: проверь DATABASE_URL")
	}
	defer pool.Close()

	// Scan записывает значение в переменную и возвращает соединение в пул.
	var result int
	if err := pool.QueryRow(ctx, "SELECT 1").Scan(&result); err != nil {
		return fmt.Errorf("не удалось выполнить SELECT 1: %w", err)
	}
	if result != 1 {
		return fmt.Errorf("неожиданный результат SELECT 1: %d", result)
	}

	var role, database string
	if err := pool.QueryRow(ctx, "SELECT current_user, current_database()").Scan(&role, &database); err != nil {
		return fmt.Errorf("не удалось проверить роль и базу: %w", err)
	}
	if role != "kesha_app" || database != "kesha_ai" {
		return fmt.Errorf("ожидалось подключение к kesha_ai под ролью kesha_app, получено %s под ролью %s", database, role)
	}

	fmt.Printf("PostgreSQL: SELECT 1 = %d, роль = %s, база = %s\n", result, role, database)
	return nil
}
