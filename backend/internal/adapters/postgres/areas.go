package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/area"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AreaRepository struct{ pool *pgxpool.Pool }

func NewAreaRepository(pool *pgxpool.Pool) AreaRepository { return AreaRepository{pool: pool} }

func (r AreaRepository) List(ctx context.Context, userID string) ([]area.Area, error) {
	rows, err := r.pool.Query(ctx, `SELECT id,name,color,emoji FROM areas WHERE user_id=$1 ORDER BY id`, userID)
	if err != nil {
		return nil, fmt.Errorf("listar áreas: %w", err)
	}
	defer rows.Close()
	var result []area.Area
	for rows.Next() {
		var a area.Area
		if err := rows.Scan(&a.ID, &a.Name, &a.Color, &a.Emoji); err != nil {
			return nil, fmt.Errorf("leer área: %w", err)
		}
		result = append(result, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recorrer áreas: %w", err)
	}
	return result, nil
}

func (r AreaRepository) Save(ctx context.Context, userID string, a area.Area) (area.Area, error) {
	var row pgx.Row
	if a.ID == "" {
		row = r.pool.QueryRow(ctx, `INSERT INTO areas (user_id,name,color,emoji) VALUES ($1,$2,$3,$4) RETURNING id`, userID, a.Name, a.Color, a.Emoji)
	} else {
		row = r.pool.QueryRow(ctx, `UPDATE areas SET name=$2,color=$3,emoji=$4 WHERE user_id=$1 AND id=$5 RETURNING id`, userID, a.Name, a.Color, a.Emoji, a.ID)
	}
	if err := row.Scan(&a.ID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return area.Area{}, area.ErrNotFound
		}
		return area.Area{}, fmt.Errorf("guardar área: %w", err)
	}
	return a, nil
}

func (r AreaRepository) Delete(ctx context.Context, userID, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM areas WHERE user_id=$1 AND id=$2`, userID, id)
	if err != nil {
		return fmt.Errorf("eliminar área: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return area.ErrNotFound
	}
	return nil
}
