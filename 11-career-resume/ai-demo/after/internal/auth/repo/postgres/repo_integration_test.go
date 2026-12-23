package postgres_test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"authdemo/internal/auth"
	"authdemo/internal/auth/repo/postgres"
	"authdemo/internal/models"
)

// Интеграционные тесты идут против настоящей PostgreSQL с применённой миграцией.
// Без TEST_DATABASE_URL они пропускаются: `make test-integration` в этом случае падает с ошибкой,
// чтобы пропуск не выглядел как «всё зелёное».
func newRepo(t *testing.T) *postgres.Repo {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(context.Background(), `TRUNCATE users, sessions RESTART IDENTITY CASCADE`); err != nil {
		t.Fatal(err)
	}
	return postgres.New(pool)
}

func TestUsersAndSessions(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	u, err := repo.CreateUser(ctx, "vasya", []byte("hash"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateUser(ctx, "vasya", []byte("hash2")); !errors.Is(err, auth.ErrLoginTaken) {
		t.Fatalf("duplicate login: got %v", err)
	}
	if _, err := repo.UserByLogin(ctx, "petya"); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("missing login: got %v", err)
	}

	s := models.Session{ID: "sid", UserID: u.ID, ExpiresAt: time.Now().Add(time.Hour).UTC().Truncate(time.Microsecond)}
	if err := repo.CreateSession(ctx, s); err != nil {
		t.Fatal(err)
	}
	got, err := repo.SessionByID(ctx, "sid")
	if err != nil || got.UserID != u.ID || !got.ExpiresAt.Equal(s.ExpiresAt) {
		t.Fatalf("session: %+v, %v", got, err)
	}
	if err := repo.DeleteSession(ctx, "sid"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SessionByID(ctx, "sid"); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("deleted session: got %v", err)
	}
}

// Спека 0001, п. 3: два одновременных запроса с одним логином — ровно один успех.
func TestCreateUserConcurrentSameLogin(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	var wg sync.WaitGroup
	errs := make([]error, 10)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = repo.CreateUser(ctx, "race", []byte("hash"))
		}()
	}
	wg.Wait()

	ok, taken := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, auth.ErrLoginTaken):
			taken++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 || taken != len(errs)-1 {
		t.Fatalf("ok=%d taken=%d", ok, taken)
	}
}
