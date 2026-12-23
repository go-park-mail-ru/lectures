# authdemo

Сервис регистрации и входа на Go.

## Запуск

```bash
cp .env.example .env
docker compose up -d postgres
make run
```

## API

- `POST /api/v1/auth/signup` — регистрация
- `POST /api/v1/auth/login` — вход
- `POST /api/v1/auth/logout` — выход
- `GET /api/v1/auth/me` — текущий пользователь

## Тесты

```bash
make test
```
