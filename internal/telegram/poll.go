// poll.go управляет циклом Long Polling: передаёт события обработчику,
// обновляет offset и ждёт перед повтором при временном сбое.
package telegram

import (
	"context"
	"errors"
	"time"
)

const (
	firstRetry = time.Second
	maxRetry   = 30 * time.Second
)

// Poll обрабатывает обновления по одному. nil от обработчика означает успех или намеренный пропуск.
func Poll(ctx context.Context, token string, handle func(Update) error, onRetry func(error, time.Duration)) error {
	client := newHTTPClient()
	endpoint := botEndpoint(token, "getUpdates")
	// Замыкание захватывает клиент и URL. В тестах fetch можно заменить функцией без сети.
	return poll(ctx, func(ctx context.Context, offset int64) ([]Update, error) {
		return getUpdates(ctx, client, endpoint, offset)
	}, handle, onRetry)
}

func poll(ctx context.Context, fetch func(context.Context, int64) ([]Update, error), handle func(Update) error, onRetry func(error, time.Duration)) error {
	// Нулевой offset при запуске позволяет получить ещё не подтверждённые события.
	var offset int64
	delay := firstRetry
	for ctx.Err() == nil {
		updates, err := fetch(ctx, offset)
		if ctx.Err() != nil {
			break
		}
		if err != nil {
			var failure *pollError
			// errors.As ищет нужный тип в цепочке ошибок и записывает указатель в failure.
			if !errors.As(err, &failure) || !failure.temporary {
				return err
			}
			// Лимит действует на нашу паузу, а не на retry_after от Telegram.
			pause := max(delay, failure.retryAfter)
			if onRetry != nil {
				onRetry(err, pause)
			}
			if !waitRetry(ctx, pause) {
				break
			}
			delay = min(delay*2, maxRetry)
			continue
		}
		// Успешный запрос, даже с пустой пачкой, сбрасывает задержку повтора.
		delay = firstRetry
		for _, update := range updates {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if update.ID < offset {
				continue
			}
			// При ошибке не продвигаем offset за это событие и не берём следующее.
			if err := handle(update); err != nil {
				return err
			}
			// Telegram подтвердит события ниже offset при следующем запросе.
			offset = update.ID + 1
		}
	}
	return ctx.Err()
}

func waitRetry(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	// select ждёт либо таймер, либо сигнал отмены, не блокируя остановку на всю паузу.
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
