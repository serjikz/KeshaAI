# KeshaAI

KeshaAI — учебный Telegram-бот на Go. Он получает текстовые сообщения через Telegram Bot API в режиме long polling, передаёт их языковой модели через OpenAI-совместимый API и возвращает ответ в тот же чат. Проект помогает разобраться в HTTP API, обработке ошибок и интеграции языковых моделей на стандартной библиотеке Go.

Бот отправляет модели одно сообщение за раз, без истории переписки. Нетекстовые сообщения пропускаются.

## Локальный запуск

Понадобятся Go 1.27.4 или новее, токен Telegram-бота от [BotFather](https://t.me/BotFather), ключ API модели и доступ к PostgreSQL. В [`config.json`](config.json) по умолчанию указан [ProxyAPI](https://proxyapi.ru/).

Перед запуском бота запусти локальный PostgreSQL и убедись, что роль `kesha_app` может подключиться к базе `kesha_ai` (см. раздел «Проверка PostgreSQL»).

Для другого OpenAI-совместимого сервера укажи его базовый HTTPS-адрес в `ai.base_url`, идентификатор модели в `ai.model` и передай ключ этого сервера в `ProxyAPIKey`. При любом адресе API бот требует непустую переменную `ProxyAPIKey` и отправляет её значение как Bearer-токен в запросах к `/chat/completions`.

Таймаут запроса в секундах задаётся в `ai.timeout_seconds`. После изменения настроек перезапусти бота.

Пример запуска для конфигурации по умолчанию из корня репозитория в PowerShell 7.2 или новее.

```powershell
$env:KeshaAITelegramToken = Read-Host -Prompt 'Токен Telegram-бота' -MaskInput
$env:ProxyAPIKey = Read-Host -Prompt 'Ключ ProxyAPI' -MaskInput
$dbPassword = Read-Host -Prompt 'PostgreSQL password (kesha_app)' -MaskInput
$previousDbString = $env:DATABASE_URL
$env:DATABASE_URL = "postgres://kesha_app:$([Uri]::EscapeDataString($dbPassword))@127.0.0.1:5432/kesha_ai?sslmode=disable"
Remove-Variable -Name dbPassword
try {
    go run ./cmd/bot
}
finally {
    $env:DATABASE_URL = $previousDbString
    Remove-Variable -Name previousDbString
}
```

Бот проверит подключение к PostgreSQL перед запуском Long Polling. Если база недоступна, запуск завершится с ошибкой. После успешного запуска отправь боту текстовое сообщение в Telegram. Для остановки нажми `Ctrl+C` в терминале.

## Тесты и отладка

```sh
go test ./...
```

Для отладки в VS Code установи расширение **Go** и выбери конфигурацию **Go: KeshaAI** в панели **Run and Debug**. Запусти VS Code с переменными окружения `KeshaAITelegramToken`, `ProxyAPIKey` и `DATABASE_URL`. Нажми `F5` для запуска отладчика.

### Проверка PostgreSQL

После запуска локального PostgreSQL, применения миграции и настройки роли `kesha_app` выполни из корня проекта в PowerShell 7.2 или новее.

```powershell
.\utils\dbcheck.ps1
```

Скрипт запросит пароль роли с маскированием ввода, передаст строку подключения к локальной базе `kesha_ai` в переменной `DATABASE_URL` и запустит `go run ./cmd/dbcheck`. При успехе утилита выведет результат `SELECT 1`, роль и имя базы, затем завершится.

## Устройство проекта

| Каталог | Назначение |
| --- | --- |
| [`cmd/bot`](cmd/bot) | Запуск, конфигурация и обработка сообщений |
| [`cmd/dbcheck`](cmd/dbcheck) | Ручная проверка подключения к PostgreSQL |
| [`internal/telegram`](internal/telegram) | Опрос Telegram Bot API и отправка ответов |
| [`internal/ai`](internal/ai) | Клиент OpenAI-совместимого Chat Completions API |
| [`docs`](docs) | [План развития](docs/KeshaAI_roadmap.md) и [описание long polling](docs/KeshaAI_long_polling.md) |

## Спецификации

- [Telegram](docs/specs/telegram.md) — получение обновлений, доставка ответов и обработка сбоев.
- [AI](docs/specs/ai.md) — требования к API модели и поведение при ошибках.
- [Контекст диалога](docs/specs/context.md) — согласованные требования к истории и сжатию. Пока не реализовано.

## Данные и доступ

Бот передаёт текст сообщений на адрес API из `config.json` и пишет в локальный лог идентификаторы чата и отправителя, а также фрагменты вопроса и ответа. В текущей версии нет списка разрешённых пользователей и лимитов на запросы от отдельного пользователя. Для локальных экспериментов используй тестового бота и сообщения без конфиденциальных данных.
