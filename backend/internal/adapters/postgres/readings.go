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
	rows, err := r.pool.Query(ctx, `SELECT id,title,url,author,status,rating FROM saved_items WHERE user_id=$1 AND noted_at IS NULL ORDER BY id DESC`, userID)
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
		row = r.pool.QueryRow(ctx, `UPDATE saved_items SET title=$3,url=$4,author=$5,status=$6,rating=$7 WHERE user_id=$1 AND id=$2 AND noted_at IS NULL RETURNING id,status,rating`, userID, item.ID, item.Title, item.URL, item.Author, item.Status, item.Rating)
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
	tag, err := r.pool.Exec(ctx, `DELETE FROM saved_items WHERE user_id=$1 AND id=$2 AND noted_at IS NULL`, userID, id)
	if err != nil {
		return fmt.Errorf("eliminar lectura: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return reading.ErrNotFound
	}
	return nil
}

func (r ReadingRepository) ListNotes(ctx context.Context, userID string) ([]reading.Note, error) {
	rows, err := r.pool.Query(ctx, `SELECT id,title,url,author,comment,rating FROM saved_items WHERE user_id=$1 AND noted_at IS NOT NULL ORDER BY noted_at DESC, id DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("listar notas: %w", err)
	}
	defer rows.Close()
	var result []reading.Note
	for rows.Next() {
		var item reading.Note
		if err := rows.Scan(&item.ID, &item.Title, &item.URL, &item.Author, &item.Comment, &item.Rating); err != nil {
			return nil, fmt.Errorf("leer nota: %w", err)
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recorrer notas: %w", err)
	}
	return result, nil
}

// SaveNote devuelve el puntaje guardado: la edición no lo toca.
func (r ReadingRepository) SaveNote(ctx context.Context, userID string, item reading.Note) (reading.Note, error) {
	var row pgx.Row
	if item.ID == "" {
		row = creationDBFor(ctx, r.pool).QueryRow(ctx, `INSERT INTO saved_items (user_id,title,url,author,comment,noted_at) VALUES ($1,$2,$3,$4,$5,now()) RETURNING id,rating`, userID, item.Title, item.URL, item.Author, item.Comment)
	} else {
		row = r.pool.QueryRow(ctx, `UPDATE saved_items SET title=$3,url=$4,author=$5,comment=$6 WHERE user_id=$1 AND id=$2 AND noted_at IS NOT NULL RETURNING id,rating`, userID, item.ID, item.Title, item.URL, item.Author, item.Comment)
	}
	if err := row.Scan(&item.ID, &item.Rating); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return reading.Note{}, reading.ErrNoteNotFound
		}
		return reading.Note{}, fmt.Errorf("guardar nota: %w", err)
	}
	return item, nil
}

func (r ReadingRepository) DeleteNote(ctx context.Context, userID, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM saved_items WHERE user_id=$1 AND id=$2 AND noted_at IS NOT NULL`, userID, id)
	if err != nil {
		return fmt.Errorf("eliminar nota: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return reading.ErrNoteNotFound
	}
	return nil
}

// Convert actualiza la misma fila, sin copiarla. Una ya convertida cuenta como lectura inexistente.
func (r ReadingRepository) Convert(ctx context.Context, userID, readingID, comment string) (reading.Note, error) {
	var item reading.Note
	err := r.pool.QueryRow(ctx, `UPDATE saved_items SET noted_at=now(),comment=$3 WHERE user_id=$1 AND id=$2 AND noted_at IS NULL RETURNING id,title,url,author,comment,rating`, userID, readingID, comment).
		Scan(&item.ID, &item.Title, &item.URL, &item.Author, &item.Comment, &item.Rating)
	if errors.Is(err, pgx.ErrNoRows) {
		return reading.Note{}, reading.ErrNotFound
	}
	if err != nil {
		return reading.Note{}, fmt.Errorf("convertir lectura en nota: %w", err)
	}
	return item, nil
}
