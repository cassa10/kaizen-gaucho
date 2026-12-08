package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
)

// Readiness es el chequeo de /readyz: la base responde y el esquema está en la versión embebida más alta.
type Readiness struct {
	pool *pgxpool.Pool
}

func NewReadiness(pool *pgxpool.Pool) Readiness {
	return Readiness{pool: pool}
}

func (r Readiness) Ready(ctx context.Context) error {
	if err := Ping(ctx, r.pool); err != nil {
		return err
	}
	db := stdlib.OpenDBFromPool(r.pool)
	defer func() { _ = db.Close() }()

	provider, err := newProvider(db)
	if err != nil {
		return err
	}
	var latest int64
	for _, s := range provider.ListSources() {
		latest = max(latest, s.Version)
	}

	// SELECT directo: goose.Provider.GetDBVersion crea goose_db_version si falta, y un probe no escribe.
	var applied int64
	var isApplied bool
	err = r.pool.QueryRow(ctx, `SELECT version_id, is_applied FROM goose_db_version ORDER BY id DESC LIMIT 1`).Scan(&applied, &isApplied)
	if err != nil {
		return fmt.Errorf("schema version: %w", err)
	}
	if !isApplied || applied < latest {
		return fmt.Errorf("schema version %d, want >= %d", applied, latest)
	}
	return nil
}
