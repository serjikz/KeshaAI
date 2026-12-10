package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"time"

	"KeshaAI/internal/telegram"
)

func main() {
	// flag.Bool возвращает *bool; flag.Parse записывает по этому адресу значение из аргументов.
	getMeOnly := flag.Bool("getme", false, "проверить профиль бота и выйти")
	flag.Parse()

	// *getMeOnly читает bool по адресу. err объявлена в if и видна только внутри него.
	if err := run(*getMeOnly); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run возвращается до вызова os.Exit: при выходе из run её defer успевают
// выполниться. Сам os.Exit завершает процесс без выполнения отложенных вызовов.
func run(getMeOnly bool) error {
	// := объявляет локальную переменную с выводом типа, как auto в C++.
	token := strings.TrimSpace(os.Getenv("KeshaAITelegramToken"))
	if token == "" {
		return fmt.Errorf("переменная окружения KeshaAITelegramToken не задана или пуста")
	}

	// Ctrl+C отменяет контекст; stop снимает подписку на сигнал при выходе из run.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if getMeOnly {
		return printProfile(ctx, token)
	}

	fmt.Println("Ожидаю сообщения. Для остановки нажми Ctrl+C.")
	send := func(chatID int64, text string) error {
		return telegram.SendMessage(ctx, token, chatID, text)
	}
	err := telegram.Poll(ctx, token, func(update telegram.Update) error {
		return echoUpdate(update, send, log.Default())
	}, func(err error, delay time.Duration) {
		fmt.Fprintf(os.Stderr, "%v; повтор через %s\n", err, delay)
	})
	// Отмена по Ctrl+C — штатное завершение, а не ошибка запуска.
	if errors.Is(err, context.Canceled) && ctx.Err() != nil {
		return nil
	}
	return err
}

func echoUpdate(update telegram.Update, send func(int64, string) error, logger *log.Logger) error {
	msg := update.Message
	if msg == nil || strings.TrimSpace(msg.Text) == "" {
		return nil // Намеренный пропуск тоже продвигает offset.
	}
	sender := "отправитель не указан"
	if from := msg.From; from != nil {
		sender = fmt.Sprintf("user_id=%d", from.ID)
		if from.Username != "" {
			sender += " @" + from.Username
		}
	}
	// %q экранирует переносы и управляющие символы, чтобы запись осталась одной строкой.
	logger.Printf("Получено текстовое сообщение: update_id=%d chat_id=%d sender=%s text=%q",
		update.ID, msg.Chat.ID, sender, msg.Text)

	// Отвечаем чату, а не отправителю. TrimSpace выше служит только проверкой.
	if err := send(msg.Chat.ID, msg.Text); err != nil {
		return fmt.Errorf("update_id=%d: %w", update.ID, err)
	}
	return nil
}

func printProfile(ctx context.Context, token string) error {
	// Дедлайн диагностики не ограничивает время жизни цикла опроса.
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	bot, err := telegram.GetMe(ctx, token)
	if err != nil {
		return err
	}
	fmt.Printf("id: %d\nfirst_name: %s\nusername: %s\n", bot.ID, bot.FirstName, bot.Username)
	return nil
}
