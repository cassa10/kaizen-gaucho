package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/weeklyreview"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// WeeklyReviewRepository implementa outbound.WeeklyReviewRepository sobre weekly_reviews y weekly_goals (migración 00021) y user_settings (00014). Embebe KanbanRepository: UserTimezone y el generador de ids vienen de ahí.
type WeeklyReviewRepository struct {
	KanbanRepository
}

var _ outbound.WeeklyReviewRepository = WeeklyReviewRepository{}

func NewWeeklyReviewRepository(pool *pgxpool.Pool, ids outbound.IDGenerator) WeeklyReviewRepository {
	return WeeklyReviewRepository{KanbanRepository: NewKanbanRepository(pool, ids)}
}

// ReviewWeekday lee el día de la Revisión semanal de user_settings. Sin fila o sin Revisión semanal configurada, nil.
func (r WeeklyReviewRepository) ReviewWeekday(ctx context.Context, userID string) (*time.Weekday, error) {
	var weekday *int
	err := r.pool.QueryRow(ctx, `SELECT weekly_review_weekday FROM user_settings WHERE user_id = $1`, userID).Scan(&weekday)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("leer día de la revisión: %w", err)
	}
	if weekday == nil {
		return nil, nil
	}
	d := time.Weekday(*weekday)
	return &d, nil
}

// ListReviews devuelve las revisiones del usuario con sus metas en una sola consulta, así que ve un único estado de la base. Orden: la semana más reciente primero y las metas por position. week_start sale como AAAA-MM-DD.
func (r WeeklyReviewRepository) ListReviews(ctx context.Context, userID, current, next string, currentOnly bool) ([]weeklyreview.Review, error) {
	rows, err := r.pool.Query(ctx,
		`WITH selected AS (
  SELECT * FROM weekly_reviews
  WHERE user_id = $1 AND (week_start = $2::date OR (NOT $4 AND week_start = $3::date))
  UNION ALL
  (SELECT * FROM weekly_reviews
   WHERE user_id = $1 AND week_start < $2::date
   ORDER BY week_start DESC
   LIMIT CASE WHEN $4 THEN 0 ELSE COALESCE(
     (SELECT review_history_weeks FROM user_settings WHERE user_id = $1), $5
   ) END)
 )
 SELECT r.id::text, to_char(r.week_start, 'YYYY-MM-DD'), r.inbox_empty, r.projects_next_action, r.waiting_reviewed, r.reminders_reviewed, r.paused_reviewed, r.notes_placed, r.goals_reviewed, g.title, g.progress FROM selected r
 LEFT JOIN weekly_goals g ON g.review_id = r.id AND g.user_id = r.user_id
 ORDER BY r.week_start DESC, g.position`,
		userID, current, next, currentOnly, settings.DefaultReviewHistoryWeeks)
	if err != nil {
		return nil, fmt.Errorf("listar revisiones: %w", err)
	}
	reviews := []weeklyreview.Review{}
	var (
		rev      weeklyreview.Review
		title    *string // NULL si la revisión no tiene metas
		progress *int
	)
	scans := []any{&rev.ID, &rev.WeekStart, &rev.Checklist.InboxEmpty, &rev.Checklist.ProjectsNextAction, &rev.Checklist.WaitingReviewed, &rev.Checklist.RemindersReviewed, &rev.Checklist.PausedReviewed, &rev.Checklist.NotesPlaced, &rev.Checklist.GoalsReviewed, &title, &progress}
	if _, err := pgx.ForEachRow(rows, scans, func() error {
		if n := len(reviews); n == 0 || reviews[n-1].ID != rev.ID {
			reviews = append(reviews, weeklyreview.Review{ID: rev.ID, WeekStart: rev.WeekStart, Checklist: rev.Checklist, Goals: []weeklyreview.Goal{}})
		}
		if title != nil {
			last := &reviews[len(reviews)-1]
			last.Goals = append(last.Goals, weeklyreview.Goal{Title: *title, Progress: *progress})
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("leer revisiones: %w", err)
	}
	return reviews, nil
}

// Upsert crea o reemplaza la revisión de rev.WeekStart en una transacción: upsert de la revisión por (user_id, week_start), que conserva el id que ya tenía (rev.ID se usa solo al crear), y reemplazo de sus metas. El upsert bloquea la fila: dos guardados de la misma semana se turnan y el segundo reemplaza las metas del primero. El updated_at de una revisión existente es clock_timestamp() en el ON CONFLICT: ese camino toma el bloqueo antes de evaluar el SET, así que el instante es posterior a la espera.
// Las metas van con position 0, 1, 2 en el orden recibido. Una cuarta, un título vacío o un avance fuera de 0 a 100 chocan con una CHECK de la base: la transacción se revierte y quedan las metas anteriores.
func (r WeeklyReviewRepository) Upsert(ctx context.Context, userID string, rev weeklyreview.Review) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	c := rev.Checklist
	var reviewID string
	err = tx.QueryRow(ctx,
		`INSERT INTO weekly_reviews (id, user_id, week_start, inbox_empty, projects_next_action, waiting_reviewed, reminders_reviewed, paused_reviewed, notes_placed, goals_reviewed) VALUES ($2, $1, $3::date, $4, $5, $6, $7, $8, $9, $10) ON CONFLICT (user_id, week_start) DO UPDATE SET inbox_empty = EXCLUDED.inbox_empty, projects_next_action = EXCLUDED.projects_next_action, waiting_reviewed = EXCLUDED.waiting_reviewed, reminders_reviewed = EXCLUDED.reminders_reviewed, paused_reviewed = EXCLUDED.paused_reviewed, notes_placed = EXCLUDED.notes_placed, goals_reviewed = EXCLUDED.goals_reviewed, updated_at = clock_timestamp() RETURNING id::text`,
		userID, rev.ID, rev.WeekStart, c.InboxEmpty, c.ProjectsNextAction, c.WaitingReviewed, c.RemindersReviewed, c.PausedReviewed, c.NotesPlaced, c.GoalsReviewed).Scan(&reviewID)
	if err != nil {
		return fmt.Errorf("guardar revisión: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM weekly_goals WHERE review_id = $2 AND user_id = $1`, userID, reviewID); err != nil {
		return fmt.Errorf("quitar metas: %w", err)
	}
	for position, g := range rev.Goals {
		id, err := r.ids.New()
		if err != nil {
			return fmt.Errorf("generar id de meta: %w", err)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO weekly_goals (id, review_id, user_id, position, title, progress) VALUES ($1, $3, $2, $4, $5, $6)`,
			id, userID, reviewID, position, g.Title, g.Progress); err != nil {
			return fmt.Errorf("guardar meta: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar revisión: %w", err)
	}
	return nil
}
