# AGENTS.md — authdemo

Учебный backend: регистрация, вход, выход, «кто я». Go, net/http, PostgreSQL (pgx), сессии в cookie.
Устроен как проекты курса «Разработка веб-сервисов на Go». Человеческое описание и API — в README.md.

## Карта

```
cmd/app/main.go                 сборка зависимостей, http.Server, graceful shutdown. Логики здесь нет
internal/auth/interfaces.go     интерфейсы Usecase и Repo + доменные ошибки (ErrLoginTaken, ...)
internal/auth/delivery/http/    хэндлеры: разбор JSON, вызов usecase, ошибка → HTTP-статус
internal/auth/usecase/          бизнес-логика: валидация, bcrypt, сессии
internal/auth/repo/postgres/    SQL через pgxpool
internal/auth/mocks/            СГЕНЕРИРОВАНО mockgen из interfaces.go
internal/middleware/            RequestLog (request-id + access log), Auth (сессия → пользователь в context)
internal/utils/ctxutil/         единственный доступ к context: User, RequestID, Logger
internal/utils/httpjson/        Decode/Write/Error для JSON
migrations/                     NNNNNN_name.up.sql / .down.sql
docs/specs/                     спеки фич; docs/decisions/ — принятые решения (ADR)
```

Зависимости только вниз: delivery → usecase → repo. HTTP-типы не попадают в usecase, SQL не попадает в delivery.

## Правила (нарушение = баг)

- Текущий пользователь — только `ctxutil.User(ctx)`. Никогда не брать user id из body, query или path.
- SQL только с плейсхолдерами `$1, $2`. `fmt.Sprintf` в запросах запрещён.
- Ошибки не игнорировать. Клиенту — только `httpjson.Error` с безопасным текстом; внутренние ошибки логировать через `ctxutil.Logger(ctx)`.
- Пароль, его хэш, id сессии и cookie не логировать и не отдавать в JSON. Ответы — отдельными структурами (`userResponse`).
- JSON разбирать только `httpjson.Decode` (лимит тела, запрет неизвестных полей).
- Схема БД меняется только новой миграцией. Старые миграции не править.
- `internal/auth/mocks/` руками не править: поменял `interfaces.go` → `make generate`.
- Новую зависимость в go.mod не добавлять без согласования. Нужное уже есть: pgx, x/crypto/bcrypt, gomock.
- Правила безопасности для auth — в `internal/auth/AGENTS.md`. Прочитай перед правкой этого пакета.

## Как работать

1. Фича затрагивает больше одного слоя → сначала спека в `docs/specs/` по `TEMPLATE.md`, потом план, потом код.
2. Сначала покажи план и список файлов, которые изменишь. Код — после подтверждения.
3. Маленькие шаги: один слой за раз, после шага `make check`.
4. Новый сценарий = новый тест. Табличные тесты, моки через gomock, хэндлеры через httptest.
5. Готово, когда: `make check` зелёный, `make test-integration` зелёный (если менялся repo или SQL), все критерии спеки покрыты тестами.
6. В конце перечисли, что сделано, какие команды запускал и что осталось непроверенным.

## Команды

```
make check             gofmt + vet + golangci-lint + go test -race + покрытие ≥ 60% (без моков)
make test-integration  тесты repo на PostgreSQL; нужна база: make db-up
make generate          перегенерировать моки
make run               запустить сервис (нужен DATABASE_URL, см. .env.example)
```

`go test ./...` без базы пропускает интеграционные тесты (SKIP). «Тесты прошли» без `make test-integration` для изменений в repo — не считается.

## Нельзя без явного разрешения человека

- Читать или менять `.env`, выводить секреты.
- `docker compose down -v`, `DROP`, `TRUNCATE` вне тестов, миграции на чужую базу.
- `git push`, `git push --force`, изменения в `.github/workflows/`.
