package postgres

import (
	"context"
	"errors"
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

func (r HabitRepository) List(ctx context.Context, userID, date string, archived bool) ([]habit.Tracking, error) {
	rows, err := r.pool.Query(ctx, `SELECT h.id, h.name, active.frequency, active.goal_days, h.weight, h.emoji, to_char(h.reminder_time, 'HH24:MI'),
			p.completed_today, p.completed_days, next.starts_on::text, next.frequency, next.goal_days,
			w.completed_days, s.steady
		FROM habits h
		JOIN users u ON u.id = h.user_id
		CROSS JOIN LATERAL (SELECT coalesce(h.archived_on, $2::date) AS day) cutoff
		LEFT JOIN LATERAL (
			SELECT frequency, goal_days FROM habit_goal_changes
			WHERE habit_id = h.id AND starts_on <= cutoff.day
			ORDER BY starts_on DESC LIMIT 1
		) previous ON true
		CROSS JOIN LATERAL (
			SELECT coalesce(previous.frequency, h.frequency) AS frequency,
				coalesce(previous.goal_days, h.goal_days) AS goal_days
		) active
		LEFT JOIN LATERAL (
			SELECT starts_on, frequency, goal_days FROM habit_goal_changes
			WHERE habit_id = h.id AND starts_on > cutoff.day AND h.archived_on IS NULL
			ORDER BY starts_on LIMIT 1
		) next ON true
		CROSS JOIN LATERAL (
			SELECT coalesce(bool_or(h.archived_on IS NULL AND c.completed_on = cutoff.day), false) AS completed_today, count(*) AS completed_days
			FROM habit_completions c
			WHERE c.habit_id = h.id AND c.completed_on BETWEEN
				CASE active.frequency
					WHEN 'weekly' THEN date_trunc('week', cutoff.day::timestamp)::date
					ELSE date_trunc('month', cutoff.day::timestamp)::date
				END AND cutoff.day
		) p
		-- La ventana de 28 días termina hoy si ya se cumplió, o ayer si no (RN-61).
		CROSS JOIN LATERAL (
			SELECT cutoff.day - CASE WHEN p.completed_today THEN 0 ELSE 1 END AS window_end
		) win
		CROSS JOIN LATERAL (
			SELECT count(*) AS completed_days
			FROM habit_completions c
			WHERE c.habit_id = h.id AND c.completed_on BETWEEN win.window_end - 27 AND win.window_end
		) w
		-- uuidv7 guarda el instante de creación en el id: así no hace falta una columna created_at.
		CROSS JOIN LATERAL (
			SELECT h.archived_on IS NULL
				AND (uuid_extract_timestamp(h.id) AT TIME ZONE u.timezone)::date <= win.window_end - 27
				AND NOT EXISTS (SELECT 1 FROM habit_goal_changes WHERE habit_id = h.id AND starts_on > win.window_end - 27)
				AND NOT EXISTS (SELECT 1 FROM habit_archive_periods WHERE habit_id = h.id AND unarchived_on > win.window_end - 27)
				AS steady
		) s
		WHERE h.user_id = $1 AND h.deleted_at IS NULL AND (h.archived_on IS NOT NULL) = $3
		ORDER BY h.archived_on DESC, h.id`, userID, date, archived)
	if err != nil {
		return nil, fmt.Errorf("listar hábitos: %w", err)
	}
	result, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (habit.Tracking, error) {
		var h habit.Tracking
		var startsOn, frequency *string
		var goalDays *int
		var windowDays int
		var steady bool
		err := row.Scan(&h.ID, &h.Name, &h.Frequency, &h.GoalDays, &h.Weight, &h.Emoji, &h.ReminderTime, &h.CompletedToday, &h.CompletedDays,
			&startsOn, &frequency, &goalDays, &windowDays, &steady)
		if err == nil && startsOn != nil {
			h.NextGoal = &habit.GoalChange{StartsOn: *startsOn, Frequency: habit.Frequency(*frequency), GoalDays: *goalDays}
		}
		if err == nil && steady {
			h.Suggestion = habit.SuggestionFor(h.Frequency, h.GoalDays, windowDays)
		}
		return h, err
	})
	if err != nil {
		return nil, fmt.Errorf("leer hábitos: %w", err)
	}
	return result, nil
}

func (r HabitRepository) Progress(ctx context.Context, userID, id, date string) (habit.Progress, error) {
	rows, err := r.pool.Query(ctx, `WITH owned AS (
			SELECT id, frequency, goal_days, archived_on, coalesce(archived_on, $3::date) AS day,
				EXISTS (
					SELECT 1 FROM habit_completions c WHERE c.habit_id = h.id AND c.completed_on <= coalesce(h.archived_on, $3::date)
				) AS has_records
			FROM habits h WHERE user_id = $1 AND id = $2 AND deleted_at IS NULL
		)
		SELECT g.frequency, p.starts_on::text, c.completed_days,
			CASE WHEN coalesce(goal.frequency, o.frequency) = g.frequency THEN coalesce(goal.goal_days, o.goal_days) END,
			n.periods_ago = 0 AND o.archived_on IS NULL, o.has_records
		FROM owned o
		CROSS JOIN (VALUES ('weekly', 'week', interval '1 week'), ('monthly', 'month', interval '1 month'))
			AS g(frequency, unit, step)
		CROSS JOIN generate_series(5, 0, -1) AS n(periods_ago)
		CROSS JOIN LATERAL (
			SELECT (date_trunc(g.unit, o.day::timestamp) - n.periods_ago * g.step)::date AS starts_on
		) p
		LEFT JOIN LATERAL (
			SELECT frequency, goal_days FROM habit_goal_changes
			WHERE habit_id = o.id AND starts_on <= p.starts_on
			ORDER BY starts_on DESC LIMIT 1
		) goal ON true
		CROSS JOIN LATERAL (
			SELECT count(*) AS completed_days
			FROM habit_completions c
			WHERE c.habit_id = o.id AND c.completed_on >= p.starts_on
				AND c.completed_on < LEAST(p.starts_on + g.step, o.day + 1)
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
	progress.Streak, err = r.streak(ctx, userID, id, date)
	return progress, err
}

// streak arma los períodos desde el primer registro: los anteriores no cambian la racha (RN-59). Cada meta rige un tramo y cada día cae en un
// solo período: si cambia la frecuencia, el último período del tramo anterior termina donde empieza el nuevo.
func (r HabitRepository) streak(ctx context.Context, userID, id, date string) (habit.Streak, error) {
	rows, err := r.pool.Query(ctx, `WITH owned AS (
			SELECT h.id, h.frequency, h.goal_days, coalesce(h.archived_on, $3::date) AS day,
				-- Sin registros arranca en el corte: con NULL la serie empezaría en -infinity y no terminaría.
				coalesce(
					(SELECT min(completed_on) FROM habit_completions WHERE habit_id = h.id), h.archived_on, $3::date
				) AS first_day
			FROM habits h
			WHERE h.user_id = $1 AND h.id = $2 AND h.deleted_at IS NULL
		), goals AS (
			SELECT frequency, goal_days, starts_on,
				coalesce(lead(starts_on) OVER (ORDER BY starts_on), 'infinity') AS ends_on
			FROM (
				SELECT frequency, goal_days, date '-infinity' AS starts_on FROM owned
				UNION ALL
				SELECT c.frequency, c.goal_days, c.starts_on
				FROM habit_goal_changes c JOIN owned o ON o.id = c.habit_id
				WHERE c.starts_on <= o.day
			) g
		)
		SELECT c.completed_days >= g.goal_days,
			p.ends_on > g.ends_on OR p.ends_on > o.day OR EXISTS (
				SELECT 1 FROM habit_archive_periods a
				WHERE a.habit_id = o.id AND a.archived_on < p.ends_on AND a.unarchived_on > p.starts_on
			)
		FROM owned o
		CROSS JOIN goals g
		JOIN (VALUES ('weekly', 'week', interval '1 week'), ('monthly', 'month', interval '1 month'))
			AS f(frequency, unit, step) ON f.frequency = g.frequency
		CROSS JOIN LATERAL generate_series(
			date_trunc(f.unit, GREATEST(g.starts_on, o.first_day)::timestamp), LEAST(g.ends_on - 1, o.day)::timestamp, f.step
		) AS s(starts_at)
		CROSS JOIN LATERAL (SELECT s.starts_at::date AS starts_on, (s.starts_at + f.step)::date AS ends_on) p
		CROSS JOIN LATERAL (
			SELECT count(*) AS completed_days
			FROM habit_completions c
			WHERE c.habit_id = o.id AND c.completed_on >= p.starts_on
				AND c.completed_on < LEAST(p.ends_on, g.ends_on, o.day + 1)
		) c
		ORDER BY p.starts_on`, userID, id, date)
	if err != nil {
		return habit.Streak{}, fmt.Errorf("consultar racha del hábito: %w", err)
	}
	periods, err := pgx.CollectRows(rows, pgx.RowToStructByPos[habit.StreakPeriod])
	if err != nil {
		return habit.Streak{}, fmt.Errorf("leer racha del hábito: %w", err)
	}
	return habit.StreakOf(periods), nil
}

func (r HabitRepository) Update(ctx context.Context, userID, date string, h habit.Habit) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("iniciar edición del hábito: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// El UPDATE bloquea el hábito para serializar ediciones de la misma cuenta.
	var originalFrequency habit.Frequency
	var originalGoal int
	err = tx.QueryRow(ctx, `UPDATE habits SET name = $3, weight = $4, emoji = $5, reminder_time = $6::time WHERE user_id = $1 AND id = $2 AND archived_on IS NULL
		RETURNING frequency, goal_days`, userID, h.ID, h.Name, h.Weight, h.Emoji, h.ReminderTime).Scan(&originalFrequency, &originalGoal)
	if errors.Is(err, pgx.ErrNoRows) {
		return habit.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("actualizar nombre del hábito: %w", err)
	}

	// Solo se reemplaza el cambio pendiente. Volver a la meta vigente lo cancela.
	if _, err := tx.Exec(ctx, `DELETE FROM habit_goal_changes WHERE habit_id = $1 AND starts_on > $2::date`, h.ID, date); err != nil {
		return fmt.Errorf("reemplazar objetivo pendiente: %w", err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO habit_goal_changes (habit_id, starts_on, frequency, goal_days)
		SELECT $1,
			CASE $3::text
				WHEN 'weekly' THEN date_trunc('week', $2::date::timestamp) + interval '1 week'
				ELSE date_trunc('month', $2::date::timestamp) + interval '1 month'
			END, $3, $4
		FROM (VALUES ($5::text, $6::integer)) AS original(frequency, goal_days)
		LEFT JOIN LATERAL (
			SELECT frequency, goal_days FROM habit_goal_changes WHERE habit_id = $1 AND starts_on <= $2::date
			ORDER BY starts_on DESC LIMIT 1
		) active ON true
		WHERE ($3, $4) IS DISTINCT FROM (
			coalesce(active.frequency, original.frequency), coalesce(active.goal_days, original.goal_days)
		)`, h.ID, date, h.Frequency, h.GoalDays, originalFrequency, originalGoal)
	if err != nil {
		return fmt.Errorf("programar objetivo del hábito: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar edición del hábito: %w", err)
	}
	return nil
}

func (r HabitRepository) Archive(ctx context.Context, userID, id, date string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE habits SET archived_on = coalesce(archived_on, $3::date)
		WHERE user_id = $1 AND id = $2 AND deleted_at IS NULL`, userID, id, date)
	if err != nil {
		return fmt.Errorf("archivar hábito: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return habit.ErrNotFound
	}
	return nil
}

func (r HabitRepository) Unarchive(ctx context.Context, userID, id, date string) error {
	// Archivar y desarchivar el mismo día no deja tramo. Un reintento no encuentra archived_on y no agrega otro.
	tag, err := r.pool.Exec(ctx, `WITH owned AS (
			SELECT id, archived_on FROM habits
			WHERE user_id = $1 AND id = $2 AND deleted_at IS NULL
			FOR UPDATE
		), archived AS (
			INSERT INTO habit_archive_periods (habit_id, archived_on, unarchived_on)
			SELECT id, archived_on, $3::date FROM owned WHERE archived_on < $3::date
			ON CONFLICT (habit_id, archived_on) DO UPDATE SET unarchived_on = EXCLUDED.unarchived_on
		)
		UPDATE habits h SET archived_on = NULL FROM owned o WHERE h.id = o.id`, userID, id, date)
	if err != nil {
		return fmt.Errorf("desarchivar hábito: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return habit.ErrNotFound
	}
	return nil
}

func (r HabitRepository) Delete(ctx context.Context, userID, id string) error {
	tag, err := r.pool.Exec(ctx, `UPDATE habits SET deleted_at = now()
		WHERE user_id = $1 AND id = $2 AND archived_on IS NOT NULL AND deleted_at IS NULL`, userID, id)
	if err != nil {
		return fmt.Errorf("eliminar hábito: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return habit.ErrNotFound
	}
	return nil
}

func (r HabitRepository) SetCompletion(ctx context.Context, userID, id, date string, completed bool) error {
	var owned bool
	err := r.pool.QueryRow(ctx, `WITH owned AS (
			SELECT id FROM habits WHERE user_id = $1 AND id = $2 AND archived_on IS NULL
			FOR UPDATE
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
	err := creationDBFor(ctx, r.pool).QueryRow(ctx, `INSERT INTO habits (user_id, name, frequency, goal_days, weight, emoji, reminder_time)
		VALUES ($1, $2, $3, $4, $5, $6, $7::time) RETURNING id`, userID, h.Name, h.Frequency, h.GoalDays, h.Weight, h.Emoji, h.ReminderTime).Scan(&h.ID)
	if err != nil {
		return habit.Habit{}, fmt.Errorf("crear hábito: %w", err)
	}
	return h, nil
}
