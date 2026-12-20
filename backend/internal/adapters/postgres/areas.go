package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/area"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AreaRepository struct{ pool *pgxpool.Pool }

func NewAreaRepository(pool *pgxpool.Pool) AreaRepository { return AreaRepository{pool: pool} }

func (r AreaRepository) List(ctx context.Context, userID string) ([]area.Summary, error) {
	rows, err := r.pool.Query(ctx, `SELECT a.id,a.name,a.color,a.emoji,a.priority,s.id,s.score,s.scored_at
 FROM areas a LEFT JOIN LATERAL (
   SELECT id,score,scored_at FROM area_scores WHERE area_id=a.id
   ORDER BY scored_at DESC,id DESC LIMIT 6
 ) s ON true WHERE a.user_id=$1 ORDER BY a.id,s.scored_at,s.id`, userID)
	if err != nil {
		return nil, fmt.Errorf("listar áreas: %w", err)
	}
	defer rows.Close()
	var result []area.Summary
	for rows.Next() {
		var a area.Area
		var scoreID *string
		var value *int
		var at *time.Time
		if err := rows.Scan(&a.ID, &a.Name, &a.Color, &a.Emoji, &a.Priority, &scoreID, &value, &at); err != nil {
			return nil, fmt.Errorf("leer área: %w", err)
		}
		if len(result) == 0 || result[len(result)-1].ID != a.ID {
			result = append(result, area.Summary{Area: a})
		}
		if value != nil {
			score := area.Score{ID: *scoreID, Value: *value, ScoredAt: *at}
			last := &result[len(result)-1]
			last.Recent = append(last.Recent, score)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recorrer áreas: %w", err)
	}
	return result, nil
}

func (r AreaRepository) Rate(ctx context.Context, userID, id string, value int) (area.Score, error) {
	var s area.Score
	err := creationDBFor(ctx, r.pool).QueryRow(ctx, `INSERT INTO area_scores(area_id,score)
 SELECT id,$3 FROM areas WHERE user_id=$1 AND id=$2
 RETURNING id,score,scored_at`, userID, id, value).Scan(&s.ID, &s.Value, &s.ScoredAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return area.Score{}, area.ErrNotFound
	}
	if err != nil {
		return area.Score{}, fmt.Errorf("puntuar área: %w", err)
	}
	return s, nil
}

func (r AreaRepository) History(ctx context.Context, userID, id string) ([]area.Score, error) {
	rows, err := r.pool.Query(ctx, `SELECT s.id,s.score,s.scored_at FROM areas a
 LEFT JOIN area_scores s ON s.area_id=a.id WHERE a.user_id=$1 AND a.id=$2
 ORDER BY s.scored_at,s.id`, userID, id)
	if err != nil {
		return nil, fmt.Errorf("consultar historial: %w", err)
	}
	defer rows.Close()
	var scores []area.Score
	for rows.Next() {
		var scoreID *string
		var value *int
		var at *time.Time
		if err := rows.Scan(&scoreID, &value, &at); err != nil {
			return nil, fmt.Errorf("leer puntaje: %w", err)
		}
		if value == nil {
			return []area.Score{}, nil
		}
		scores = append(scores, area.Score{ID: *scoreID, Value: *value, ScoredAt: *at})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recorrer historial: %w", err)
	}
	if scores == nil {
		return nil, area.ErrNotFound
	}
	return scores, nil
}

func (r AreaRepository) Save(ctx context.Context, userID string, a area.Area) (area.Area, error) {
	var row pgx.Row
	if a.ID == "" {
		row = creationDBFor(ctx, r.pool).QueryRow(ctx, `INSERT INTO areas (user_id,name,color,emoji,priority) VALUES ($1,$2,$3,$4,$5) RETURNING id`, userID, a.Name, a.Color, a.Emoji, a.Priority)
	} else {
		row = r.pool.QueryRow(ctx, `UPDATE areas SET name=$2,color=$3,emoji=$4,priority=$6 WHERE user_id=$1 AND id=$5 RETURNING id`, userID, a.Name, a.Color, a.Emoji, a.ID, a.Priority)
	}
	if err := row.Scan(&a.ID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return area.Area{}, area.ErrNotFound
		}
		return area.Area{}, fmt.Errorf("guardar área: %w", err)
	}
	return a, nil
}

func (r AreaRepository) DeleteScore(ctx context.Context, userID, id, scoreID string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM area_scores s USING areas a
 WHERE a.user_id=$1 AND a.id=$2 AND s.area_id=a.id AND s.id=$3`, userID, id, scoreID)
	if err != nil {
		return fmt.Errorf("eliminar puntuación: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return area.ErrScoreNotFound
	}
	return nil
}

// Delete elimina el área y, en la misma transacción, desvincula sus proyectos del área y del objetivo (RN-57). Se hace a mano porque la FK sola nula el área antes de que el borrado en cascada de los objetivos nule el objetivo, y deja un objetivo sin área.
func (r AreaRepository) Delete(ctx context.Context, userID, id string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit
	// FOR UPDATE choca con el KEY SHARE que toma por FK un LinkProject en curso: espera su commit y el UPDATE de abajo ya ve el vínculo, o el vínculo espera este borrado y falla con 422. Un área ajena o inexistente no devuelve fila y el DELETE da area.ErrNotFound.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM areas WHERE user_id=$1 AND id=$2 FOR UPDATE`, userID, id); err != nil {
		return fmt.Errorf("bloquear área: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE projects SET area_id = NULL, goal_id = NULL WHERE user_id=$1 AND area_id=$2`, userID, id); err != nil {
		return fmt.Errorf("desvincular proyectos: %w", err)
	}
	tag, err := tx.Exec(ctx, `DELETE FROM areas WHERE user_id=$1 AND id=$2`, userID, id)
	if err != nil {
		return fmt.Errorf("eliminar área: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return area.ErrNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar eliminación: %w", err)
	}
	return nil
}
