package service_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"go-picpay-simplified/internal/client"
	"go-picpay-simplified/internal/db"
	"go-picpay-simplified/internal/service"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

func projectRoot(t *testing.T) string {
	t.Helper()
	_, f, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(f), "..", ".."))
}

func readSQLFile(t *testing.T, parts ...string) string {
	t.Helper()
	root := projectRoot(t)
	p := filepath.Join(append([]string{root}, parts...)...)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return string(b)
}

func TestTransfer_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in -short mode")
	}
	ctx := context.Background()

	pgContainer, err := postgres.Run(ctx,
		"postgres:16-alpine",
		postgres.WithDatabase("picpay"),
		postgres.WithUsername("picpay"),
		postgres.WithPassword("picpay"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		t.Skipf("postgres container: %v (docker required)", err)
	}
	t.Cleanup(func() {
		_ = testcontainers.TerminateContainer(pgContainer)
	})

	connStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}

	pool, err := pgxpool.New(ctx, connStr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	if _, err := pool.Exec(ctx, readSQLFile(t, "sql", "schema.sql")); err != nil {
		t.Fatal(err)
	}
	if err := db.EnsureTransferIdempotencyTable(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, readSQLFile(t, "sql", "seed.sql")); err != nil {
		t.Fatal(err)
	}

	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","data":{"authorization":true}}`))
	}))
	t.Cleanup(authSrv.Close)
	notifySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(notifySrv.Close)

	svc := service.NewTransferService(
		pool,
		client.NewAuthorizer(authSrv.URL, 5*time.Second),
		client.NewNotifier(notifySrv.URL, 5*time.Second),
		slog.Default(),
	)

	res, replay, err := svc.Transfer(ctx, 4, 15, 10_000, "idem-int-1")
	if err != nil {
		t.Fatal(err)
	}
	if replay {
		t.Fatal("first call should not be replay")
	}
	if res.TransferID < 1 {
		t.Fatalf("bad transfer id %d", res.TransferID)
	}

	res2, replay2, err := svc.Transfer(ctx, 4, 15, 10_000, "idem-int-1")
	if err != nil {
		t.Fatal(err)
	}
	if !replay2 || res2.TransferID != res.TransferID {
		t.Fatalf("replay: got id=%d replay=%v want same id=%d", res2.TransferID, replay2, res.TransferID)
	}

	_, _, err = svc.Transfer(ctx, 4, 15, 20_000, "idem-int-1")
	if err != service.ErrIdempotencyConflict {
		t.Fatalf("want idempotency conflict, got %v", err)
	}
}
