# Локальная настройка Docker и PostgreSQL (Windows)

Ручная памятка для разработчика KeshaAI. Это не инструкция запуска для агента и не спецификация поведения бота. Выполнять команды по шагам в PowerShell; ничего не устанавливать повторно, если нужный компонент уже работает.

## 1. Подготовить WSL 2

В диспетчере задач Windows (`Ctrl+Shift+Esc` → Производительность → ЦП) проверить, что виртуализация включена.

```powershell
wsl --status
wsl --version
```

Если WSL не установлен, открыть PowerShell от имени администратора:

```powershell
wsl --install --no-distribution
```

Перезагрузить Windows, если потребуется. Отдельный дистрибутив Ubuntu для Docker Desktop не нужен. Обновить WSL при необходимости (`wsl --update`); проверить, что WSL 2 выбран по умолчанию и версия WSL удовлетворяет требованиям Docker Desktop.

## 2. Установить и проверить Docker Desktop

1. Скачать [Docker Desktop для Windows](https://www.docker.com/products/docker-desktop/) с официального сайта, выбрав архитектуру своего процессора (для x86-64 — AMD64).
2. Установить Docker Desktop с backend WSL 2.
3. Запустить Docker Desktop из меню «Пуск» и дождаться готовности движка в режиме Linux-контейнеров.
4. В PowerShell проверить:

```powershell
docker --version
docker version
docker run --rm hello-world
```

`docker version` должен показать Client и Server; тестовый контейнер — строку `Hello from Docker!`. Если CLI установлен, но появляется ошибка соединения с `dockerDesktopLinuxEngine`, сначала запустить Docker Desktop и дождаться готовности движка.

Образ (image) — шаблон со средой и программой; контейнер — его запущенный или остановленный экземпляр. `--rm` удаляет тестовый контейнер после завершения, но не образ.

## 3. Скачать образ PostgreSQL

```powershell
docker pull postgres:17
docker images
```

Используем официальный образ PostgreSQL 17. Тег `17` фиксирует основную версию, но при обновлении образа может меняться минорная версия.

## 4. Создать основной контейнер и базу

Этот шаг нужен только при первом создании. Если контейнер уже существует, перейти к разделу 7.

В PowerShell 7.2+ ввести уникальный локальный пароль администратора, без кавычек, со скрытым вводом:

```powershell
$env:POSTGRES_PASSWORD = Read-Host -Prompt 'Database password' -MaskInput
if ([string]::IsNullOrWhiteSpace($env:POSTGRES_PASSWORD)) { throw 'Password must not be empty' }
```

`-MaskInput` доступен в PowerShell 7.2+. Если используешь Windows PowerShell 5.1, можно ввести пароль через `Read-Host` без этого флага: ввод будет виден, поэтому убедись, что экран никто не видит, и не записывай сеанс. Пароль не выводить в чат, логи, команды Git или файлы репозитория. Переменная действует в текущем процессе PowerShell и передаётся запускаемым из него дочерним процессам. В другом окне терминала нужно задать её заново.

В этом же окне выполнить (обратная кавычка в конце строки — перенос команды PowerShell, после неё не должно быть пробелов):

```powershell
docker run -d `
  --name kesha-postgres `
  -p 127.0.0.1:5432:5432 `
  -e POSTGRES_USER=postgres `
  -e POSTGRES_PASSWORD `
  -e POSTGRES_DB=kesha_ai `
  -v kesha_pgdata:/var/lib/postgresql/data `
  postgres:17
```

| Параметр | Назначение |
| --- | --- |
| `-d` | Запуск в фоне |
| `--name kesha-postgres` | Имя контейнера |
| `-p 127.0.0.1:5432:5432` | Порт Windows 5432 → порт PostgreSQL 5432 внутри контейнера, доступ с локального компьютера |
| `POSTGRES_USER=postgres` | Администратор PostgreSQL (суперпользователь), не пользователь приложения |
| `-e POSTGRES_PASSWORD` | Передача значения одноимённой переменной окружения без записи пароля в команду |
| `POSTGRES_DB=kesha_ai` | Создание основной базы при первой инициализации |
| `-v kesha_pgdata:/var/lib/postgresql/data` | Именованный Docker Volume для данных PostgreSQL 17 |

Проверить результат:

```powershell
docker ps
docker logs kesha-postgres
docker exec kesha-postgres pg_isready -U postgres -d kesha_ai
```

Контейнер должен иметь статус `Up`, а `pg_isready` — сообщить `accepting connections`.

После успешного создания удалить пароль только из текущего окружения PowerShell (сам пароль PostgreSQL не меняется):

```powershell
Remove-Item Env:POSTGRES_PASSWORD
```

Переменные `POSTGRES_*` задают параметры первой инициализации пустого хранилища; изменение их значений при повторном запуске с существующим Volume не создаёт заново пользователя/базу и не сбрасывает пароль. Пароль, переданный Docker как переменная окружения, остаётся доступным пользователям с доступом к конфигурации контейнера. Не публиковать полный вывод `docker inspect`.

## 5. Подключиться и проверить SQL

```powershell
docker exec -it kesha-postgres psql -U postgres -d kesha_ai
```

`exec -it` запускает интерактивный клиент `psql` внутри работающего контейнера. Приглашение `kesha_ai=#` показывает имя базы; `#` означает работу под суперпользователем.

Внутри `psql`:

```sql
SELECT current_database(), current_user;
```

Ожидаемый результат: `kesha_ai`, `postgres`. Это проверка локального подключения внутри контейнера; для проверки TCP-аутентификации и пароля внутри контейнера можно дополнительно использовать:

```powershell
docker exec -it kesha-postgres psql -h 127.0.0.1 -U postgres -d kesha_ai -W
```

Эта команда подключается по TCP к серверу внутри контейнера, не проверяя перенаправление порта Windows. Подключение из Windows через клиент или будущий Go-код проверяется отдельно по `127.0.0.1:5432`.

## 6. Создать учебную базу

В `psql`, подключённом к `kesha_ai`, один раз выполнить:

```sql
CREATE DATABASE kesha_lab;
```

Команды клиента `psql` (без точки с запятой):

```text
\l
\c kesha_lab
\dt
\q
```

- `\l` — показать базы данных; если список открылся в постраничном просмотре, нажать `q`.
- `\c kesha_lab` — переключиться на учебную базу.
- `\dt` — показать таблицы текущей базы.
- `\q` — выйти из `psql` обратно в PowerShell; сервер останется запущен.

Учебные таблицы создаём в `kesha_lab`; схему `kesha_ai` в дальнейшем будем развивать через миграции.

## 7. Повседневная работа

| Команда PowerShell | Назначение |
| --- | --- |
| `docker ps` | Работающие контейнеры |
| `docker ps -a` | Все контейнеры, включая остановленные |
| `docker logs kesha-postgres` | Диагностика запуска PostgreSQL |
| `docker stop kesha-postgres` | Остановить сервер |
| `docker start kesha-postgres` | Запустить существующий контейнер |
| `docker volume ls` | Список именованных хранилищ |
| `docker exec -it kesha-postgres psql -U postgres -d kesha_lab` | Открыть учебную базу |
| `docker exec -it kesha-postgres psql -U postgres -d kesha_ai` | Открыть основную базу |

При следующем запуске ноутбука открыть Docker Desktop, выполнить `docker ps -a`, при необходимости запустить существующий контейнер командой `docker start kesha-postgres`, затем подключиться через `psql`. Повторный `docker run` не нужен.

Volume `kesha_pgdata` хранит данные обеих баз независимо от жизненного цикла контейнера. Не удалять Volume ради исправления ошибки запуска: это приведёт к потере находящихся в нём данных. Volume не заменяет резервную копию.

## 8. Диагностика

Если `docker ps` пуст, проверить `docker ps -a`. При статусе `Exited (1)` прочитать `docker logs kesha-postgres`.

Ошибка `Database is uninitialized and superuser password is not specified` означает, что при инициализации не передан непустой пароль. Если это именно первый неудачный запуск, база не была создана и в контейнере нет нужных данных, можно удалить только остановленный контейнер (`docker rm kesha-postgres`, без удаления Volume), задать пароль в текущем PowerShell и повторить шаг 4. Если данные уже есть или причина другая, не удалять контейнер вслепую.

Не обходить эту ошибку через `POSTGRES_HOST_AUTH_METHOD=trust`: для доступа по сети необходимо сохранять аутентификацию.

## 9. Состояние окружения после ручной настройки

| Компонент | Значение |
| --- | --- |
| Docker | 29.10.2 (проверенная версия CLI) |
| PostgreSQL | 17.12 на момент проверки |
| Образ | `postgres:17` |
| Контейнер | `kesha-postgres` |
| Адрес подключения из Windows | `127.0.0.1:5432` |
| Администратор | `postgres` |
| Volume | `kesha_pgdata` |
| Основная база | `kesha_ai` |
| Учебная база | `kesha_lab` |

WSL 2 и Docker установлены, `hello-world` выполнен, PostgreSQL запущен, подключение через `psql` и наличие обеих баз подтверждены. В DBeaver проверены отдельные подключения к `kesha_lab` и `kesha_ai`. На локальной базе `kesha_ai` применена первая миграция Goose `00001_init_schema.sql` и проверена ER-диаграмма. Подключение Go пока не реализовано. Порядок дальнейших миграций описан в [отдельной памятке](migrations.md).

**Не путать учебную и тестовую базы.** `kesha_lab` предназначена для ручных SQL-экспериментов. По этапу 3.1 roadmap отдельно предстоит развернуть экземпляр PostgreSQL той же основной версии для автоматизированных интеграционных тестов (предварительно `kesha-postgres-test`, порт Windows `5433`, база `kesha_test`, отдельные данные и реквизиты). Он ещё не создан. Роль приложения `kesha_app` создана, ограниченные права проверены. Порядок повторной настройки описан в [памятке по доступу к БД](database-access.md). Интеграционные тесты остаются следующим шагом.

## Официальная документация

- [WSL: команды](https://learn.microsoft.com/en-us/windows/wsl/basic-commands)
- [Docker Desktop: установка на Windows](https://docs.docker.com/desktop/setup/install/windows-install/)
- [Docker Desktop: WSL 2 backend](https://docs.docker.com/desktop/features/wsl/)
- [Официальный образ PostgreSQL](https://hub.docker.com/_/postgres)
