//go:build integration

package postgres

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/ids"
	"github.com/jackc/pgx/v5/pgxpool"
)

// testPool es el único pool del paquete (rol kaizen_app). Es nil si faltan las variables de entorno: los tests se saltean.
var testPool *pgxpool.Pool

// testAppName es el application_name de las sesiones de esta corrida. waitBlockedBy cuenta solo las que lo llevan: otra corrida que use la misma base no entra en la cuenta.
var testAppName string

// TestMain migra una sola vez (kaizen_migrator) y abre un solo pool (kaizen_app) para todo el paquete: los tests no repiten ni lo uno ni lo otro.
func TestMain(m *testing.M) {
	os.Exit(runWithDatabase(m))
}

func runWithDatabase(m *testing.M) int {
	migrateURL := os.Getenv("KAIZEN_TEST_MIGRATE_DATABASE_URL")
	appURL := os.Getenv("KAIZEN_TEST_DATABASE_URL")
	if migrateURL == "" || appURL == "" {
		return m.Run()
	}
	id, err := ids.New()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ids.New: %v\n", err)
		return 1
	}
	testAppName = "kaizen-test-" + id.String()
	// Tope para migrar y abrir el pool: una base que no responde no cuelga el paquete hasta el -timeout de go test.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := MigrateUp(ctx, migrateURL); err != nil {
		fmt.Fprintf(os.Stderr, "MigrateUp: %v\n", err)
		return 1
	}
	pool, err := newTestPool(ctx, appURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "NewPool: %v\n", err)
		return 1
	}
	defer pool.Close()
	testPool = pool
	return m.Run()
}

// newTestPool abre el pool de tests como NewPool, pero con testAppName en cada sesión.
func newTestPool(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errInvalidURL
	}
	cfg.ConnConfig.RuntimeParams["application_name"] = testAppName
	return pgxpool.NewWithConfig(ctx, cfg)
}

// Roles separados como en producción: las migraciones corren con kaizen_migrator y el pool, con kaizen_app.
func TestMigrateUpAndPing(t *testing.T) {
	if testPool == nil {
		t.Skip("KAIZEN_TEST_MIGRATE_DATABASE_URL o KAIZEN_TEST_DATABASE_URL no definidas")
	}
	ctx := context.Background()

	// TestMain ya migró: dos veces más, porque goose debe ser idempotente.
	for i := range 2 {
		if err := MigrateUp(ctx, os.Getenv("KAIZEN_TEST_MIGRATE_DATABASE_URL")); err != nil {
			t.Fatalf("MigrateUp intento %d: %v", i+1, err)
		}
	}

	if err := Ping(ctx, testPool); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if err := NewReadiness(testPool).Ready(ctx); err != nil {
		t.Fatalf("Ready tras migrar: %v", err)
	}
}
