package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"KeshaAI/internal/telegram"
)

func main() {
	// Переменная из части до ';' видна только внутри if. Ошибка в Go —
	// возвращаемое значение, а не исключение; nil означает успех.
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

	// Контекст передаёт дедлайн запросу и чтению ответа. Go позволяет вернуть
	// два значения напрямую: здесь это контекст и функция его отмены.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	// defer вызывает cancel при выходе из функции, даже при раннем return.
	// По назначению это похоже на scope guard, но привязано к функции, не к блоку.
	defer cancel()

	bot, err := telegram.GetMe(ctx, token)
	if err != nil {
		return err
	}
	fmt.Printf("id: %d\nfirst_name: %s\nusername: %s\n", bot.ID, bot.FirstName, bot.Username)
	return nil
}
