# Subscription Service

Репозиторий: https://github.com/Suryouman/subscription-service

REST-сервис для агрегации данных об онлайн-подписках пользователей: CRUDL по
подпискам и подсчёт суммарной стоимости за период с фильтрами по пользователю и
названию сервиса.

Тестовое задание Junior Golang Developer (Effective Mobile).

## Стек

- **Go 1.22** — `net/http`, `log/slog`
- **PostgreSQL 16** — хранение, миграции через `golang-migrate`
- **chi** — роутер и middleware
- **Swagger UI** — встроенная (`go:embed`) OpenAPI-спека
- **Docker Compose** — запуск всего стека одной командой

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
| `LOG_LEVEL` / `LOG_FORMAT` | `info` / `json` | логирование |

## Тесты

```bash
make test
```

Покрыты доменные правила (`MonthYear`, валидация) и бизнес-логика сервиса через
in-memory фейк репозитория.
