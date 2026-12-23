# authdemo

Учебный backend на Go для лекции 11 курса «Разработка веб-сервисов на Go»: регистрация, вход, выход и профиль текущего пользователя. Устроен как командные проекты курса (delivery / usecase / repo, сессии в PostgreSQL) и подготовлен для работы с ИИ-агентами.

## Запуск

```bash
cp .env.example .env
make db-up          # PostgreSQL в Docker, миграция применяется при первом старте
make run            # http://localhost:8080
```

## API

| Метод | Путь | Тело | Ответ |
|---|---|---|---|
| POST | `/api/v1/auth/signup` | `{"login","password"}` | 201 `{"id","login"}` + cookie; 400 — невалидный ввод; 409 — логин занят |
| POST | `/api/v1/auth/login` | `{"login","password"}` | 200 `{"id","login"}` + cookie; 401 — неверная пара |
| POST | `/api/v1/auth/logout` | — | 204 всегда |
| GET | `/api/v1/auth/me` | — | 200 `{"id","login"}`; 401 без сессии |

```bash
curl -i -c cj -H 'Content-Type: application/json' \
  -d '{"login":"vasya","password":"password1"}' localhost:8080/api/v1/auth/signup
curl -b cj localhost:8080/api/v1/auth/me
```

## Разработка

| Команда | Что делает |
|---|---|
| `make check` | gofmt, vet, golangci-lint, тесты с `-race`, покрытие ≥ 60% без моков |
| `make test-integration` | тесты repo на настоящей PostgreSQL |
| `make generate` | моки из `internal/auth/interfaces.go` |

## Файлы для ИИ-агентов

| Файл | Зачем |
|---|---|
| `AGENTS.md` | Главный контекст: карта, правила, как работать, команды. Читают Codex, Cursor, Copilot, Kilo и др. |
| `CLAUDE.md` | Одна строка `@AGENTS.md`: Claude Code читает CLAUDE.md |
| `internal/auth/AGENTS.md` | Инварианты безопасности пакета; агенты подхватывают ближайший AGENTS.md |
| `docs/specs/` | Спеки фич: `0001-auth.md` (сделано), `0002-change-password.md` (задача для демо), `TEMPLATE.md` |
| `docs/decisions/` | Принятые решения, чтобы агент их не «переизобретал» |
| `.claude/skills/add-endpoint/` | Пошаговая процедура «добавить ручку» |
| `.github/pull_request_template.md` | Раздел «что сгенерировано и как проверено» |
| `.github/workflows/ci.yml` | Тот же `make check` + интеграционные тесты на каждый PR |
