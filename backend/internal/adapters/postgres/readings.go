package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ReadingRepository struct{ pool *pgxpool.Pool }

func NewReadingRepository(pool *pgxpool.Pool) ReadingRepository {
	return ReadingRepository{pool: pool}
}

func (r ReadingRepository) List(ctx context.Context, userID string) ([]reading.Reading, error) {
	rows, err := r.pool.Query(ctx, `SELECT id,title,url,author,status,rating FROM saved_items WHERE user_id=$1 ORDER BY id DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("listar lecturas: %w", err)
	}
	defer rows.Close()
	var result []reading.Reading
	for rows.Next() {
		var item reading.Reading
		if err := rows.Scan(&item.ID, &item.Title, &item.URL, &item.Author, &item.Status, &item.Rating); err != nil {
			return nil, fmt.Errorf("leer lectura: %w", err)
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recorrer lecturas: %w", err)
	}
	return result, nil
}

// Save devuelve el estado y el puntaje que quedaron guardados: en el alta los pone la base.
func (r ReadingRepository) Save(ctx context.Context, userID string, item reading.Reading) (reading.Reading, error) {
	var row pgx.Row
	if item.ID == "" {
		row = creationDBFor(ctx, r.pool).QueryRow(ctx, `INSERT INTO saved_items (user_id,title,url,author) VALUES ($1,$2,$3,$4) RETURNING id,status,rating`, userID, item.Title, item.URL, item.Author)
	} else {
		row = r.pool.QueryRow(ctx, `UPDATE saved_items SET title=$3,url=$4,author=$5,status=$6,rating=$7 WHERE user_id=$1 AND id=$2 RETURNING id,status,rating`, userID, item.ID, item.Title, item.URL, item.Author, item.Status, item.Rating)
	}
	if err := row.Scan(&item.ID, &item.Status, &item.Rating); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return reading.Reading{}, reading.ErrNotFound
		}
		return reading.Reading{}, fmt.Errorf("guardar lectura: %w", err)
	}
	return item, nil
}

func (r ReadingRepository) Delete(ctx context.Context, userID, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM saved_items WHERE user_id=$1 AND id=$2`, userID, id)
	if err != nil {
		return fmt.Errorf("eliminar lectura: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return reading.ErrNotFound
	}
	return nil
}
