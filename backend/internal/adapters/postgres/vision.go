package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/vision"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type VisionRepository struct{ pool *pgxpool.Pool }

func NewVisionRepository(pool *pgxpool.Pool) VisionRepository { return VisionRepository{pool: pool} }

func (r VisionRepository) UserTimezone(ctx context.Context, userID string) (string, error) {
	return NewSettingsRepository(r.pool).UserTimezone(ctx, userID)
}

func (r VisionRepository) Get(ctx context.Context, userID string, year int) (vision.Annual, error) {
	v := vision.Annual{Year: year}
	err := r.pool.QueryRow(ctx, `SELECT body, updated_at FROM annual_visions WHERE user_id=$1 AND year=$2`, userID, year).Scan(&v.Text, &v.UpdatedAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return vision.Annual{}, fmt.Errorf("leer visión anual: %w", err)
	}
	return v, nil
}

func (r VisionRepository) ListBefore(ctx context.Context, userID string, year int) ([]vision.Annual, error) {
	rows, err := r.pool.Query(ctx, `SELECT year, body FROM annual_visions
 WHERE user_id=$1 AND year<$2 ORDER BY year DESC`, userID, year)
	if err != nil {
		return nil, fmt.Errorf("listar visiones anteriores: %w", err)
	}
	history, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (vision.Annual, error) {
		var v vision.Annual
		err := row.Scan(&v.Year, &v.Text)
		return v, err
	})
	if err != nil {
		return nil, fmt.Errorf("leer visiones anteriores: %w", err)
	}
	return history, nil
}

func (r VisionRepository) Upsert(ctx context.Context, userID string, v vision.Annual) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO annual_visions (user_id, year, body, updated_at) VALUES ($1,$2,$3,$4)
 ON CONFLICT (user_id, year) DO UPDATE SET body=EXCLUDED.body, updated_at=EXCLUDED.updated_at`, userID, v.Year, v.Text, v.UpdatedAt)
	if err != nil {
		return fmt.Errorf("guardar visión anual: %w", err)
	}
	return nil
}
