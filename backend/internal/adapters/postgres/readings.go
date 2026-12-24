package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// noteSelect lee notas de la relación n, con su lugar y el nombre actual del destino (RN-71).
const noteSelect = `SELECT n.id,n.title,n.url,n.author,n.comment,n.rating,
 CASE WHEN n.archived THEN 'archive' WHEN n.project_id IS NOT NULL THEN 'project' WHEN n.area_id IS NOT NULL THEN 'area' WHEN n.resource_id IS NOT NULL THEN 'resource' ELSE 'unfiled' END,
 coalesce(n.project_id,n.area_id,n.resource_id), coalesce(p.title,a.name,r.name),
 coalesce(p.status IN ('completed','archived') AND NOT n.archived, false)
 FROM %s n
 LEFT JOIN projects p ON p.id=n.project_id AND p.user_id=n.user_id
 LEFT JOIN areas a ON a.id=n.area_id AND a.user_id=n.user_id
 LEFT JOIN resources r ON r.id=n.resource_id AND r.user_id=n.user_id`

// writtenNote envuelve un INSERT o UPDATE terminado en RETURNING * para devolver la nota como la lee la lista.
func writtenNote(write string) string {
	return "WITH written AS (" + write + ") " + fmt.Sprintf(noteSelect, "written")
}

func scanNote(row pgx.Row) (reading.Note, error) {
	var n reading.Note
	err := row.Scan(&n.ID, &n.Title, &n.URL, &n.Author, &n.Comment, &n.Rating, &n.Place.Type, &n.Place.ID, &n.Place.Name, &n.Pending)
	return n, err
}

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
	rows, err := r.pool.Query(ctx, fmt.Sprintf(noteSelect, "saved_items")+` WHERE n.user_id=$1 AND n.noted_at IS NOT NULL ORDER BY n.noted_at DESC, n.id DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("listar notas: %w", err)
	}
	defer rows.Close()
	var result []reading.Note
	for rows.Next() {
		item, err := scanNote(rows)
		if err != nil {
			return nil, fmt.Errorf("leer nota: %w", err)
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recorrer notas: %w", err)
	}
	return result, nil
}

// SaveNote devuelve el puntaje y el lugar guardados: la edición no los toca.
func (r ReadingRepository) SaveNote(ctx context.Context, userID string, item reading.Note) (reading.Note, error) {
	var row pgx.Row
	if item.ID == "" {
		row = creationDBFor(ctx, r.pool).QueryRow(ctx, writtenNote(`INSERT INTO saved_items (user_id,title,url,author,comment,noted_at) VALUES ($1,$2,$3,$4,$5,now()) RETURNING *`), userID, item.Title, item.URL, item.Author, item.Comment)
	} else {
		row = r.pool.QueryRow(ctx, writtenNote(`UPDATE saved_items SET title=$3,url=$4,author=$5,comment=$6 WHERE user_id=$1 AND id=$2 AND noted_at IS NOT NULL RETURNING *`), userID, item.ID, item.Title, item.URL, item.Author, item.Comment)
	}
	saved, err := scanNote(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return reading.Note{}, reading.ErrNoteNotFound
	}
	if err != nil {
		return reading.Note{}, fmt.Errorf("guardar nota: %w", err)
	}
	return saved, nil
}

// PlaceNote cambia el lugar en una sola sentencia; archivar deja las tres columnas como están: son el origen. La FK compuesta rechaza un destino ajeno o inexistente (23503): reading.ErrPlaceID. Sin nota no hay fila que chequear, así que gana reading.ErrNoteNotFound.
func (r ReadingRepository) PlaceNote(ctx context.Context, userID, id string, p reading.Place) (reading.Note, error) {
	note, err := scanNote(r.pool.QueryRow(ctx, writtenNote(`UPDATE saved_items SET archived = $3 = 'archive',
 project_id = CASE $3 WHEN 'project' THEN $4::uuid WHEN 'archive' THEN project_id END,
 area_id = CASE $3 WHEN 'area' THEN $4::uuid WHEN 'archive' THEN area_id END,
 resource_id = CASE $3 WHEN 'resource' THEN $4::uuid WHEN 'archive' THEN resource_id END
 WHERE user_id=$1 AND id=$2 AND noted_at IS NOT NULL RETURNING *`), userID, id, string(p.Type), p.ID))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return reading.Note{}, reading.ErrNoteNotFound
	case isForeignKeyViolation(err):
		return reading.Note{}, reading.ErrPlaceID
	case err != nil:
		return reading.Note{}, fmt.Errorf("cambiar lugar de la nota: %w", err)
	}
	return note, nil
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
	item, err := scanNote(r.pool.QueryRow(ctx, writtenNote(`UPDATE saved_items SET noted_at=now(),comment=$3 WHERE user_id=$1 AND id=$2 AND noted_at IS NULL RETURNING *`), userID, readingID, comment))
	if errors.Is(err, pgx.ErrNoRows) {
		return reading.Note{}, reading.ErrNotFound
	}
	if err != nil {
		return reading.Note{}, fmt.Errorf("convertir lectura en nota: %w", err)
	}
	return item, nil
}
