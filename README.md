# KeshaAI

KeshaAI — учебный Telegram-бот на Go. Он получает текстовые сообщения через Telegram Bot API в режиме long polling, передаёт их языковой модели через OpenAI-совместимый API и возвращает ответ в тот же чат. Проект помогает разобраться в HTTP API, обработке ошибок и интеграции языковых моделей на стандартной библиотеке Go.

Бот отправляет модели одно сообщение за раз, без истории переписки. Нетекстовые сообщения пропускаются.

## Локальный запуск

Понадобятся Go 1.27.4 или новее, токен Telegram-бота от [BotFather](https://t.me/BotFather), ключ API модели и доступ к PostgreSQL. В [`config.json`](config.json) по умолчанию указан [ProxyAPI](https://proxyapi.ru/).

Перед запуском бота запусти локальный PostgreSQL и убедись, что роль `kesha_app` может подключиться к базе `kesha_ai` (см. раздел «Проверка PostgreSQL»).

Строка подключения без пароля находится в `postgres.dsn` файла `config.json`. Пароль роли `kesha_app` передай в переменной окружения `KeshaAIDataBaseAppPassword`. После создания переменной окружения пользователя Windows перезапусти терминал или VS Code, чтобы новый процесс её получил.

Для другого OpenAI-совместимого сервера укажи его базовый HTTPS-адрес в `ai.base_url`, идентификатор модели в `ai.model` и передай ключ этого сервера в `ProxyAPIKey`. При любом адресе API бот требует непустую переменную `ProxyAPIKey` и отправляет её значение как Bearer-токен в запросах к `/chat/completions`.

Таймаут запроса в секундах задаётся в `ai.timeout_seconds`. После изменения настроек перезапусти бота.

Пример запуска для конфигурации по умолчанию из корня репозитория в PowerShell 7.2 или новее.

```powershell
$env:KeshaAITelegramToken = Read-Host -Prompt 'Токен Telegram-бота' -MaskInput
$env:ProxyAPIKey = Read-Host -Prompt 'Ключ ProxyAPI' -MaskInput
go run ./cmd/bot
```

Бот проверит подключение к PostgreSQL перед запуском Long Polling. Если база недоступна, запуск завершится с ошибкой. После успешного запуска отправь боту текстовое сообщение в Telegram. Для остановки нажми `Ctrl+C` в терминале.

При текстовых сообщениях от известного отправителя бот находит или создаёт пользователя в таблице `users`. После нескольких сообщений проверь в DBeaver, что для одного Telegram ID существует одна запись:

```sql
SELECT id, telegram_id, created_at FROM users ORDER BY id;
```

## Тесты и отладка

Обычные тесты запускаются без Docker и PostgreSQL.

```sh
go test ./...
```

Для интеграционных тестов нужны запущенный Docker и Goose CLI `v3.30.2`, доступный в `PATH`. Testcontainers `v0.45.0` автоматически запускает отдельный контейнер из образа `postgres:17` с динамическим портом, создаёт временную БД `kesha_test`, применяет миграции из `migrations/` и настраивает роль `kesha_app`. Учётные данные генерируются тестом, контейнер и его данные удаляются после выполнения.

Запуск интеграционных тестов пакета PostgreSQL из корня проекта:

```powershell
go test -tags=integration -count=1 -v ./internal/postgres
```

Тег `integration` включает интеграционные тесты, а `-count=1` отключает кеширование результатов. Для двух последовательных запусков `TestGetOrCreateUser` используй:

```powershell
go test -tags=integration -run '^TestGetOrCreateUser$' -count=2 -v ./internal/postgres
```

Если запуск завершился ошибкой, проверь доступность Docker (`docker info`) и Goose (`goose -version`). При первом запуске Docker может загрузить образы PostgreSQL и служебного контейнера Ryuk. Состояние ресурсов после теста можно проверить командами `docker ps -a` и `docker volume ls`.

Для отладки в VS Code установи расширение **Go** и выбери конфигурацию **Go: KeshaAI** в панели **Run and Debug**. Запусти VS Code с переменными окружения `KeshaAITelegramToken`, `ProxyAPIKey` и `KeshaAIDataBaseAppPassword`. Нажми `F5` для запуска отладчика.

### Проверка PostgreSQL

После запуска локального PostgreSQL, применения миграции и настройки роли `kesha_app` выполни из корня проекта в PowerShell 7.2 или новее.

```powershell
.\utils\dbcheck.ps1
```

Скрипт запустит `go run ./cmd/dbcheck`. Утилита использует `postgres.dsn` и `KeshaAIDataBaseAppPassword`, как основной бот. При успехе выведет результат `SELECT 1`, роль и имя базы, затем завершится.

## Устройство проекта

| Каталог | Назначение |
| --- | --- |
| [`cmd/bot`](cmd/bot) | Запуск и обработка сообщений |
| [`cmd/dbcheck`](cmd/dbcheck) | Ручная проверка подключения к PostgreSQL |
| [`internal/config`](internal/config) | Загрузка настроек и получение пароля PostgreSQL |
| [`internal/postgres`](internal/postgres) | Пул соединений PostgreSQL и доступ к данным пользователей |
| [`internal/telegram`](internal/telegram) | Опрос Telegram Bot API и отправка ответов |
| [`internal/ai`](internal/ai) | Клиент OpenAI-совместимого Chat Completions API |
| [`docs`](docs) | [План развития](docs/KeshaAI_roadmap.md) и [описание long polling](docs/KeshaAI_long_polling.md) |

## Спецификации

- [Telegram](docs/specs/telegram.md) — получение обновлений, доставка ответов и обработка сбоев.
- [AI](docs/specs/ai.md) — требования к API модели и поведение при ошибках.
- [Контекст диалога](docs/specs/context.md) — согласованные требования к истории и сжатию. Пока не реализовано.

## Данные и доступ

Бот хранит Telegram ID известных отправителей в PostgreSQL, передаёт текст сообщений на адрес API из `config.json` и пишет в локальный лог идентификаторы чата и отправителя, а также фрагменты вопроса и ответа. В текущей версии нет списка разрешённых пользователей и лимитов на запросы от отдельного пользователя. Для локальных экспериментов используй тестового бота и сообщения без конфиденциальных данных.
