package main

import (
	"context"
	"fmt"
	"os"

	"KeshaAI/internal/config"
	"KeshaAI/internal/postgres"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	password, err := config.PostgresPassword()
	if err != nil {
		return err
	}
	cfg, err := config.LoadPostgres("config.json")
	if err != nil {
		return err
	}

	// Один контекст ограничивает время подключения и обоих запросов.
	ctx, cancel := context.WithTimeout(context.Background(), postgres.ConnectTimeout)
	defer cancel()

	pool, err := postgres.NewPool(ctx, cfg.DSN, password)
	if err != nil {
		return err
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
