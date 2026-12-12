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
	cfg, err := loadAIConfig("config.json")
	if err != nil {
		return err
	}
	provider := ai.NewProxyAPIClient(cfg.BaseURL, cfg.Model, apiKey, cfg.Timeout)
	messageLog := messageLogger{
		logger: log.Default(),
		model:  cfg.Model,
		redact: strings.NewReplacer(token, "[скрыто]", apiKey, "[скрыто]"),
	}

	// Ctrl+C отменяет контекст; stop снимает подписку на сигнал при выходе из run.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	fmt.Println("Ожидаю сообщения. Для остановки нажми Ctrl+C.")
	send := func(ctx context.Context, chatID int64, text string) error {
		return telegram.SendMessage(ctx, token, chatID, text)
	}
	err = telegram.Poll(ctx, token, func(update telegram.Update) error {
		return replyToUpdate(ctx, update, provider, send, messageLog)
	}, func(err error, delay time.Duration) {
		fmt.Fprintf(os.Stderr, "%v; повтор через %s\n", err, delay)
	})
	// Отмена по Ctrl+C — штатное завершение, а не ошибка запуска.
	if errors.Is(err, context.Canceled) && ctx.Err() != nil {
		return nil
	}
	return err
}
