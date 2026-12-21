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

func (r HabitRepository) UserTimezone(ctx context.Context, userID string) (string, error) {
	return NewSettingsRepository(r.pool).UserTimezone(ctx, userID)
}

func (r HabitRepository) List(ctx context.Context, userID, date string) ([]habit.Tracking, error) {
	rows, err := r.pool.Query(ctx, `SELECT h.id, h.name, h.frequency, h.goal_days, p.completed_today, p.completed_days
		FROM habits h
		CROSS JOIN LATERAL (
			SELECT coalesce(bool_or(c.completed_on = $2::date), false) AS completed_today, count(*) AS completed_days
			FROM habit_completions c
			WHERE c.habit_id = h.id AND c.completed_on BETWEEN
				CASE h.frequency
					WHEN 'weekly' THEN date_trunc('week', $2::date::timestamp)::date
					ELSE date_trunc('month', $2::date::timestamp)::date
				END AND $2::date
		) p
		WHERE h.user_id = $1 ORDER BY h.id`, userID, date)
	if err != nil {
		return nil, fmt.Errorf("listar hábitos: %w", err)
	}
	result, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (habit.Tracking, error) {
		var h habit.Tracking
		err := row.Scan(&h.ID, &h.Name, &h.Frequency, &h.GoalDays, &h.CompletedToday, &h.CompletedDays)
		return h, err
	})
	if err != nil {
		return nil, fmt.Errorf("leer hábitos: %w", err)
	}
	return result, nil
}

func (r HabitRepository) Progress(ctx context.Context, userID, id, date string) (habit.Progress, error) {
	rows, err := r.pool.Query(ctx, `WITH owned AS (
			SELECT id, frequency, goal_days,
				EXISTS (
					SELECT 1 FROM habit_completions c WHERE c.habit_id = h.id AND c.completed_on <= $3::date
				) AS has_records
			FROM habits h WHERE user_id = $1 AND id = $2
		)
		SELECT g.frequency, p.starts_on::text, c.completed_days,
			CASE WHEN o.frequency = g.frequency THEN o.goal_days END,
			n.periods_ago = 0, o.has_records
		FROM owned o
		CROSS JOIN (VALUES ('weekly', 'week', interval '1 week'), ('monthly', 'month', interval '1 month'))
			AS g(frequency, unit, step)
		CROSS JOIN generate_series(5, 0, -1) AS n(periods_ago)
		CROSS JOIN LATERAL (
			SELECT (date_trunc(g.unit, $3::date::timestamp) - n.periods_ago * g.step)::date AS starts_on
		) p
		CROSS JOIN LATERAL (
			SELECT count(*) AS completed_days
			FROM habit_completions c
			WHERE c.habit_id = o.id AND c.completed_on >= p.starts_on
				AND c.completed_on < LEAST(p.starts_on + g.step, $3::date + 1)
		) c
		ORDER BY g.frequency, p.starts_on`, userID, id, date)
	if err != nil {
		return habit.Progress{}, fmt.Errorf("consultar seguimiento del hábito: %w", err)
	}
	defer rows.Close()
	var progress habit.Progress
	for rows.Next() {
		var period habit.Period
		var frequency habit.Frequency
		if err := rows.Scan(&frequency, &period.StartsOn, &period.CompletedDays, &period.GoalDays, &period.InProgress, &progress.HasRecords); err != nil {
			return habit.Progress{}, fmt.Errorf("leer período del hábito: %w", err)
		}
		if frequency == habit.Weekly {
			progress.Weekly = append(progress.Weekly, period)
		} else {
			progress.Monthly = append(progress.Monthly, period)
		}
	}
	if err := rows.Err(); err != nil {
		return habit.Progress{}, fmt.Errorf("leer seguimiento del hábito: %w", err)
	}
	if len(progress.Weekly) == 0 {
		return habit.Progress{}, habit.ErrNotFound
	}
	return progress, nil
}

func (r HabitRepository) SetCompletion(ctx context.Context, userID, id, date string, completed bool) error {
	var owned bool
	err := r.pool.QueryRow(ctx, `WITH owned AS (
			SELECT id FROM habits WHERE user_id = $1 AND id = $2
		), marked AS (
			INSERT INTO habit_completions (habit_id, completed_on)
			SELECT id, $3::date FROM owned WHERE $4::boolean
			ON CONFLICT (habit_id, completed_on) DO NOTHING
		), unmarked AS (
			DELETE FROM habit_completions c USING owned h
			WHERE c.habit_id = h.id AND c.completed_on = $3::date AND NOT $4::boolean
		)
		SELECT EXISTS (SELECT 1 FROM owned)`, userID, id, date, completed).Scan(&owned)
	if err != nil {
		return fmt.Errorf("actualizar cumplimiento del hábito: %w", err)
	}
	if !owned {
		return habit.ErrNotFound
	}
	return nil
}

func (r HabitRepository) Create(ctx context.Context, userID string, h habit.Habit) (habit.Habit, error) {
	err := creationDBFor(ctx, r.pool).QueryRow(ctx, `INSERT INTO habits (user_id, name, frequency, goal_days)
		VALUES ($1, $2, $3, $4) RETURNING id`, userID, h.Name, h.Frequency, h.GoalDays).Scan(&h.ID)
	if err != nil {
		return habit.Habit{}, fmt.Errorf("crear hábito: %w", err)
	}
	return h, nil
}
