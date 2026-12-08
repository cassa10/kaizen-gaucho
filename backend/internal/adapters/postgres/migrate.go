package postgres

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/cassa10/kaizen-gaucho/backend/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// MigrateUp aplica las migraciones embebidas. Debe correr con el rol kaizen_migrator.
func MigrateUp(ctx context.Context, url string) error {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return errInvalidURL
	}
	db := stdlib.OpenDB(*cfg)
	defer func() { _ = db.Close() }()

	provider, err := newProvider(db)
	if err != nil {
		return fmt.Errorf("goose provider: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("migrate up: %w", err)
	}
	return nil
}

func newProvider(db *sql.DB) (*goose.Provider, error) {
	return goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
}
