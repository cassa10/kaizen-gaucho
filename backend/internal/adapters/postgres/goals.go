package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/goal"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// goalAreaFK es la FK compuesta (area_id, user_id) de la migración 00029.
const goalAreaFK = "goals_area_id_user_id_fkey"

type GoalRepository struct{ pool *pgxpool.Pool }

func NewGoalRepository(pool *pgxpool.Pool) GoalRepository { return GoalRepository{pool: pool} }

// List devuelve los objetivos de la cuenta: primero los de áreas prioritarias, después por orden de creación del área y del objetivo, como las áreas (RN-56). El id del área mantiene juntos los objetivos de cada una.
func (r GoalRepository) List(ctx context.Context, userID string) ([]goal.Goal, error) {
	rows, err := r.pool.Query(ctx, `SELECT g.id,g.title,g.area_id,g.horizon,g.quarter,g.year
 FROM goals g JOIN areas a ON a.id=g.area_id AND a.user_id=g.user_id
 WHERE g.user_id=$1 ORDER BY a.priority DESC,a.id,g.id`, userID)
	if err != nil {
		return nil, fmt.Errorf("listar objetivos: %w", err)
	}
	defer rows.Close()
	goals := []goal.Goal{}
	for rows.Next() {
		var g goal.Goal
		if err := rows.Scan(&g.ID, &g.Title, &g.AreaID, &g.Horizon, &g.Quarter, &g.Year); err != nil {
			return nil, fmt.Errorf("leer objetivo: %w", err)
		}
		goals = append(goals, g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("recorrer objetivos: %w", err)
	}
	return goals, nil
}

// Save crea el objetivo si g.ID está vacío y si no lo reemplaza. Un área ajena o inexistente choca con la FK compuesta goals_area_id_user_id_fkey (23503): goal.ErrArea. Un objetivo ajeno o inexistente es goal.ErrNotFound (RN-19). Al reemplazar, si el objetivo cambia de área, lo conservan solo los proyectos y las metas semanales que también tienen vinculada el área nueva, en la misma transacción; las áreas de unos y otras no cambian (RN-57, RN-50).
func (r GoalRepository) Save(ctx context.Context, userID string, g goal.Goal) (goal.Goal, error) {
	tx, err := creationDBFor(ctx, r.pool).Begin(ctx)
	if err != nil {
		return goal.Goal{}, fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	var row pgx.Row
	if g.ID == "" {
		row = tx.QueryRow(ctx, `INSERT INTO goals (user_id,area_id,title,horizon,quarter,year) VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
			userID, g.AreaID, g.Title, string(g.Horizon), g.Quarter, g.Year)
	} else {
		// FOR UPDATE espera a un LinkProject o a un guardado de revisión en curso (su KEY SHARE): los DELETE de abajo ya ven el vínculo. Si el objetivo es ajeno no devuelve fila y el UPDATE de goals da ErrNotFound.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM goals WHERE user_id = $1 AND id = $2 FOR UPDATE`, userID, g.ID); err != nil {
			return goal.Goal{}, fmt.Errorf("bloquear objetivo: %w", err)
		}
		// Los vínculos que quedan siguen al objetivo por la FK (ON UPDATE CASCADE), que exige el área nueva en el proyecto o la meta: los demás se quitan antes. Si el objetivo es ajeno, no toca nada.
		// shortcut: borrar a la vez un proyecto que conserva el objetivo puede dar 40P01 (500, sin cambios), subir a bloquear antes esos proyectos si aparece.
		if _, err := tx.Exec(ctx, `DELETE FROM project_goals pg WHERE pg.user_id = $1 AND pg.goal_id = $2 AND pg.area_id <> $3
 AND NOT EXISTS (SELECT 1 FROM project_areas pa WHERE pa.project_id = pg.project_id AND pa.area_id = $3)`, userID, g.ID, g.AreaID); err != nil {
			return goal.Goal{}, fmt.Errorf("desvincular proyectos: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM weekly_goal_goals wg WHERE wg.user_id = $1 AND wg.goal_id = $2 AND wg.area_id <> $3
 AND NOT EXISTS (SELECT 1 FROM weekly_goal_areas wa WHERE wa.weekly_goal_id = wg.weekly_goal_id AND wa.user_id = wg.user_id AND wa.area_id = $3)`, userID, g.ID, g.AreaID); err != nil {
			return goal.Goal{}, fmt.Errorf("desvincular metas: %w", err)
		}
		row = tx.QueryRow(ctx, `UPDATE goals SET area_id=$3,title=$4,horizon=$5,quarter=$6,year=$7 WHERE user_id=$1 AND id=$2 RETURNING id`,
			userID, g.ID, g.AreaID, g.Title, string(g.Horizon), g.Quarter, g.Year)
	}
	if err := row.Scan(&g.ID); err != nil {
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return goal.Goal{}, goal.ErrNotFound
		case violates(err, pgForeignKeyViolation, goalAreaFK):
			return goal.Goal{}, goal.ErrArea
		}
		return goal.Goal{}, fmt.Errorf("guardar objetivo: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return goal.Goal{}, fmt.Errorf("confirmar objetivo: %w", err)
	}
	return g, nil
}

// Delete borra un objetivo propio; uno ajeno o inexistente es goal.ErrNotFound (RN-19).
func (r GoalRepository) Delete(ctx context.Context, userID, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM goals WHERE user_id=$1 AND id=$2`, userID, id)
	if err != nil {
		return fmt.Errorf("eliminar objetivo: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return goal.ErrNotFound
	}
	return nil
}
