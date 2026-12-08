// Package postgres implementa la persistencia con pgx y goose. Es la única capa que conoce SQL.
package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// errInvalidURL reemplaza el error de pgx: puede incluir la URL con la contraseña.
var errInvalidURL = errors.New("invalid database url")

// NewPool no conecta todavía: la disponibilidad de la base se mide en /readyz.
func NewPool(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errInvalidURL
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}

func Ping(ctx context.Context, pool *pgxpool.Pool) error {
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("postgres ping: %w", err)
	}
	return nil
}
