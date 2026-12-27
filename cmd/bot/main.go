package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"time"

	"KeshaAI/internal/ai"
	"KeshaAI/internal/config"
	"KeshaAI/internal/postgres"
	"KeshaAI/internal/telegram"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run возвращается до вызова os.Exit: при выходе из run её defer успевают
// выполниться. Сам os.Exit завершает процесс без выполнения отложенных вызовов.
func run() error {
	// := объявляет локальную переменную с выводом типа, как auto в C++.
	token := strings.TrimSpace(os.Getenv("KeshaAITelegramToken"))
	if token == "" {
		return fmt.Errorf("переменная окружения KeshaAITelegramToken не задана или пуста")
	}
	apiKey := strings.TrimSpace(os.Getenv("ProxyAPIKey"))
	if apiKey == "" {
		return fmt.Errorf("переменная окружения ProxyAPIKey не задана или пуста")
	}
	dbPassword, err := config.PostgresPassword()
	if err != nil {
		return err
	}
	cfg, err := config.Load("config.json")
	if err != nil {
		return err
	}
	provider := ai.NewProxyAPIClient(cfg.AI.BaseURL, cfg.AI.Model, apiKey, cfg.AI.Timeout)
	messageLog := messageLogger{
		logger: log.Default(),
		model:  cfg.AI.Model,
		redact: strings.NewReplacer(token, "[скрыто]", apiKey, "[скрыто]", dbPassword, "[скрыто]"),
	}

	// Ctrl+C отменяет контекст; stop снимает подписку на сигнал при выходе из run.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	pool, err := postgres.NewPool(ctx, cfg.Postgres.DSN, dbPassword)
	if err != nil {
		return err
	}
	defer pool.Close()

	// Дедлайн проверки подключения действует только при запуске бота.
	checkCtx, cancel := context.WithTimeout(ctx, postgres.ConnectTimeout)
	err = pool.Ping(checkCtx)
	cancel()
	if err != nil {
		if errors.Is(err, context.Canceled) && ctx.Err() != nil {
			return nil
		}
		return fmt.Errorf("не удалось подключиться к PostgreSQL: %w", err)
	}
	fmt.Println("Подключение к PostgreSQL успешно.")
	users := postgres.NewStore(pool)

	fmt.Println("Ожидаю сообщения. Для остановки нажми Ctrl+C.")
	send := func(ctx context.Context, chatID int64, text string) error {
		return telegram.SendMessage(ctx, token, chatID, text)
	}
	err = telegram.Poll(ctx, token, func(update telegram.Update) error {
		return replyToUpdate(ctx, update, users, provider, send, messageLog)
	}, func(err error, delay time.Duration) {
		fmt.Fprintf(os.Stderr, "%v; повтор через %s\n", err, delay)
	})
	// Отмена по Ctrl+C — штатное завершение, а не ошибка запуска.
	if errors.Is(err, context.Canceled) && ctx.Err() != nil {
		return nil
	}
	return err
}
