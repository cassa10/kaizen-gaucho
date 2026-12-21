package postgres

import (
	"context"
	"fmt"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/habit"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type HabitRepository struct{ pool *pgxpool.Pool }

func NewHabitRepository(pool *pgxpool.Pool) HabitRepository { return HabitRepository{pool: pool} }

func (r HabitRepository) List(ctx context.Context, userID string) ([]habit.Habit, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, name, frequency, goal_days FROM habits WHERE user_id = $1 ORDER BY id`, userID)
	if err != nil {
		return nil, fmt.Errorf("listar hábitos: %w", err)
	}
	result, err := pgx.CollectRows(rows, pgx.RowToStructByPos[habit.Habit])
	if err != nil {
		return nil, fmt.Errorf("leer hábitos: %w", err)
	}
	return result, nil
}

func (r HabitRepository) Create(ctx context.Context, userID string, h habit.Habit) (habit.Habit, error) {
	err := creationDBFor(ctx, r.pool).QueryRow(ctx, `INSERT INTO habits (user_id, name, frequency, goal_days)
		VALUES ($1, $2, $3, $4) RETURNING id`, userID, h.Name, h.Frequency, h.GoalDays).Scan(&h.ID)
	if err != nil {
		return habit.Habit{}, fmt.Errorf("crear hábito: %w", err)
	}
	return h, nil
}
