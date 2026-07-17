# Subscription Service

Репозиторий: https://github.com/Suryouman/subscription-service

REST-сервис для агрегации данных об онлайн-подписках пользователей: CRUDL по
подпискам и подсчёт суммарной стоимости за период с фильтрами по пользователю и
названию сервиса.

Тестовое задание Junior Golang Developer (Effective Mobile).

## Стек

- **Go 1.22** — `net/http`, `log/slog`
- **PostgreSQL 16** — хранение, миграции через `golang-migrate`
- **chi** — роутер и middleware (логирование, recover, rate limiting)
- **Swagger UI** — встроенная (`go:embed`) OpenAPI-спека
- **Docker Compose** — запуск всего стека одной командой
- **GitHub Actions** — CI: lint, unit- и integration-тесты, сборка бинарника и Docker-образа

## Запуск

```bash
docker compose up --build
```

Поднимется Postgres, применятся миграции, запустится приложение:

- Swagger UI: `http://localhost:8080/swagger/`
- Health: `http://localhost:8080/healthz`

Остановить и удалить данные — `docker compose down -v`.

## Работа с API

Все запросы удобно выполнять через **Swagger UI** (`/swagger/`) — там описаны все
эндпоинты, параметры и примеры, запросы отправляются прямо из браузера.

Для **Postman** импортируйте OpenAPI-спеку `docs/swagger.yaml`
(*Import → File*) — коллекция со всеми эндпоинтами создастся автоматически.

## Эндпоинты

| Метод | Путь | Описание |
|-------|------|----------|
| POST | `/api/v1/subscriptions` | создать подписку |
| GET | `/api/v1/subscriptions` | список (фильтры `user_id`, `service_name`, пагинация `limit`/`offset`) |
| GET | `/api/v1/subscriptions/{id}` | получить по id |
| PUT | `/api/v1/subscriptions/{id}` | заменить |
| DELETE | `/api/v1/subscriptions/{id}` | удалить |
| GET | `/api/v1/subscriptions/cost` | суммарная стоимость за период |
| GET | `/healthz` | health-check |
| GET | `/swagger/` | Swagger UI |

Даты — в формате `MM-YYYY`, цена — целое число рублей.

## Семантика подсчёта стоимости

Стоимость за период считается по accrual-модели (начисление по месяцам): для
каждой подписки `price × (число активных месяцев на пересечении срока жизни
подписки и окна [from, to])`, затем сумма по всем подходящим подпискам.

Границы включительные, гранулярность — месяц. Если `from` не задан — считаем от
начала подписки; если `to` не задан для бессрочной подписки — по текущий месяц.
Пример: 400 ₽/мес весь 2025 год, `from=01-2025&to=12-2025` → `400 × 12 = 4800`.

## Структура проекта

```
cmd/subscriptions   — точка входа, wiring, graceful shutdown
internal/config     — конфигурация
internal/logger     — фабрика slog-логгера
internal/domain     — сущности, тип MonthYear, валидация
internal/repository — PostgreSQL: пул соединений, CRUDL, SQL агрегации
internal/service    — бизнес-логика
internal/handler    — HTTP: роутинг, DTO, middleware, Swagger
docs                — OpenAPI-спека (go:embed)
migrations          — SQL-миграции
```

Слои зависят «внутрь»: `handler → service → repository → domain`.

## Конфигурация

Параметры берутся из `.env` (см. `.env.example`). Основное:

| Переменная | Дефолт | Описание |
|-----------|--------|----------|
| `HTTP_HOST` / `HTTP_PORT` | `0.0.0.0` / `8080` | адрес HTTP-сервера |
| `POSTGRES_HOST` / `POSTGRES_PORT` | `localhost` / `5432` | адрес БД |
| `POSTGRES_USER` / `POSTGRES_PASSWORD` | `postgres` / `postgres` | креды БД |
| `POSTGRES_DB` | `subscriptions` | имя базы |
| `RATE_LIMIT_ENABLED` | `true` | вкл/выкл rate limiting |
| `RATE_LIMIT_REQUESTS` | `60` | лимит запросов на IP за окно |
| `RATE_LIMIT_WINDOW` | `1m` | окно лимита (напр. `1m`, `30s`) |
| `LOG_LEVEL` / `LOG_FORMAT` | `info` / `json` | логирование |

## Rate limiting (защита от флуда)

Эндпоинты `/api/v1/subscriptions/*` защищены middleware на основе алгоритма
**token bucket** с ключом по IP клиента (`internal/handler/ratelimit.go`). Каждый
клиент получает `RATE_LIMIT_REQUESTS` запросов за окно `RATE_LIMIT_WINDOW`;
токены пополняются равномерно. При превышении лимита возвращается
`429 Too Many Requests` с заголовком `Retry-After` и стандартным JSON-конвертом
ошибки. `/healthz` и `/swagger/` не лимитируются (мониторинг и документация).
Реализация — на стандартной библиотеке, без внешних зависимостей; отключается
через `RATE_LIMIT_ENABLED=false`.

## Тесты

**Unit** — доменные правила (`MonthYear`, валидация), бизнес-логика сервиса через
in-memory фейк репозитория и rate limiter:

```bash
make test
```

**Integration** — реальный репозиторий против живого PostgreSQL (CRUDL и подсчёт
стоимости). Тесты под build-тегом `integration`, сами применяют миграцию и
чистят таблицу между кейсами:

```bash
# поднять только БД
docker compose up -d db
# прогнать интеграционные тесты (POSTGRES_* берутся из окружения или дефолты)
make test-integration
```

## CI/CD

GitHub Actions (`.github/workflows/ci.yml`) на каждый push в `main` и на каждый
pull request:

- **lint** — `gofmt` и `go vet`;
- **unit-test** — `go test ./... -race`;
- **integration-test** — поднимает сервис `postgres:16` и гоняет тесты с тегом
  `integration`;
- **build** — `go build ./...` и сборка Docker-образа из `Dockerfile`.
