package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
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

// ListReviews devuelve las revisiones del usuario con sus metas y vínculos en una sola consulta, así que ve un único estado de la base. Orden: la semana más reciente primero, las metas por position, las acciones por id, las áreas por id y los objetivos por área e id. week_start sale como AAAA-MM-DD. Una acción cuenta como hecha solo si se completó hasta el último día de esa semana, en la zona del usuario.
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
 SELECT r.id::text, to_char(r.week_start, 'YYYY-MM-DD'), r.inbox_empty, r.projects_next_action, r.waiting_reviewed, r.reminders_reviewed, r.paused_reviewed, r.notes_placed, r.goals_reviewed, r.goals_have_actions, g.id::text, g.title, g.progress,
 COALESCE((SELECT jsonb_agg(jsonb_build_object('id', a.id, 'title', a.title, 'projectTitle', p.title, 'done', a.done AND a.done_at < ((r.week_start + 7)::timestamp AT TIME ZONE u.timezone)) ORDER BY a.id)
   FROM weekly_goal_actions wa JOIN next_actions a ON a.id = wa.action_id AND a.user_id = wa.user_id
   LEFT JOIN projects p ON p.id = a.project_id AND p.user_id = a.user_id
   WHERE wa.weekly_goal_id = g.id AND wa.user_id = $1), '[]'),
 ARRAY(SELECT area_id::text FROM weekly_goal_areas WHERE weekly_goal_id = g.id AND user_id = $1 ORDER BY area_id),
 ARRAY(SELECT goal_id::text FROM weekly_goal_goals WHERE weekly_goal_id = g.id AND user_id = $1 ORDER BY area_id, goal_id)
 FROM selected r
 JOIN users u ON u.id = r.user_id
 LEFT JOIN weekly_goals g ON g.review_id = r.id AND g.user_id = r.user_id
 ORDER BY r.week_start DESC, g.position`,
		userID, current, next, currentOnly, settings.DefaultReviewHistoryWeeks)
	if err != nil {
		return nil, fmt.Errorf("listar revisiones: %w", err)
	}
	reviews := []weeklyreview.Review{}
	var (
		rev      weeklyreview.Review
		goalID   *string // NULL si la revisión no tiene metas, como title y progress
		title    *string
		progress *int
		actions  []weeklyreview.GoalAction
		areaIDs  []string
		goalIDs  []string
	)
	scans := []any{&rev.ID, &rev.WeekStart, &rev.Checklist.InboxEmpty, &rev.Checklist.ProjectsNextAction, &rev.Checklist.WaitingReviewed, &rev.Checklist.RemindersReviewed, &rev.Checklist.PausedReviewed, &rev.Checklist.NotesPlaced, &rev.Checklist.GoalsReviewed, &rev.Checklist.GoalsHaveActions, &goalID, &title, &progress, &actions, &areaIDs, &goalIDs}
	if _, err := pgx.ForEachRow(rows, scans, func() error {
		if n := len(reviews); n == 0 || reviews[n-1].ID != rev.ID {
			reviews = append(reviews, weeklyreview.Review{ID: rev.ID, WeekStart: rev.WeekStart, Checklist: rev.Checklist, Goals: []weeklyreview.Goal{}})
		}
		if goalID != nil {
			last := &reviews[len(reviews)-1]
			last.Goals = append(last.Goals, weeklyreview.Goal{ID: *goalID, Title: *title, Progress: *progress, Actions: actions, AreaIDs: areaIDs, GoalIDs: goalIDs})
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("leer revisiones: %w", err)
	}
	return reviews, nil
}

// Upsert crea o reemplaza la revisión de rev.WeekStart en una transacción: upsert de la revisión por (user_id, week_start), que conserva el id que ya tenía (rev.ID se usa solo al crear), y reemplazo de sus metas. El upsert bloquea la fila: dos guardados de la misma semana se turnan y el segundo reemplaza las metas del primero. El updated_at de una revisión existente es clock_timestamp() en el ON CONFLICT: ese camino toma el bloqueo antes de evaluar el SET, así que el instante es posterior a la espera.
// Las metas van con position 0, 1, 2 en el orden recibido y conservan su id: se borran todas y se reinsertan, así reordenarlas no choca con UNIQUE(review_id, position); los vínculos se van en cascada y se vuelven a insertar. Un id de meta que no es de esta semana, o un vínculo ajeno o inexistente, devuelve el error de dominio sin guardar nada. Una cuarta, un título vacío o un avance fuera de 0 a 100 chocan con una CHECK de la base: la transacción se revierte y quedan las metas anteriores.
func (r WeeklyReviewRepository) Upsert(ctx context.Context, userID string, rev weeklyreview.Review) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op después de Commit

	c := rev.Checklist
	var reviewID string
	err = tx.QueryRow(ctx,
		`INSERT INTO weekly_reviews (id, user_id, week_start, inbox_empty, projects_next_action, waiting_reviewed, reminders_reviewed, paused_reviewed, notes_placed, goals_reviewed, goals_have_actions) VALUES ($2, $1, $3::date, $4, $5, $6, $7, $8, $9, $10, $11) ON CONFLICT (user_id, week_start) DO UPDATE SET inbox_empty = EXCLUDED.inbox_empty, projects_next_action = EXCLUDED.projects_next_action, waiting_reviewed = EXCLUDED.waiting_reviewed, reminders_reviewed = EXCLUDED.reminders_reviewed, paused_reviewed = EXCLUDED.paused_reviewed, notes_placed = EXCLUDED.notes_placed, goals_reviewed = EXCLUDED.goals_reviewed, goals_have_actions = EXCLUDED.goals_have_actions, updated_at = clock_timestamp() RETURNING id::text`,
		userID, rev.ID, rev.WeekStart, c.InboxEmpty, c.ProjectsNextAction, c.WaitingReviewed, c.RemindersReviewed, c.PausedReviewed, c.NotesPlaced, c.GoalsReviewed, c.GoalsHaveActions).Scan(&reviewID)
	if err != nil {
		return fmt.Errorf("guardar revisión: %w", err)
	}
	if err := checkGoalLinks(ctx, tx, userID, reviewID, rev.Goals); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM weekly_goals WHERE review_id = $2 AND user_id = $1`, userID, reviewID); err != nil {
		return fmt.Errorf("quitar metas: %w", err)
	}
	for position, g := range rev.Goals {
		id := g.ID
		if id == "" {
			if id, err = r.ids.New(); err != nil {
				return fmt.Errorf("generar id de meta: %w", err)
			}
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO weekly_goals (id, review_id, user_id, position, title, progress) VALUES ($1, $3, $2, $4, $5, $6)`,
			id, userID, reviewID, position, g.Title, g.Progress); err != nil {
			return fmt.Errorf("guardar meta: %w", err)
		}
		// Las áreas van antes que los objetivos: su FK las exige.
		for _, l := range []struct {
			sql string
			ids []string
		}{
			{`INSERT INTO weekly_goal_areas (weekly_goal_id, area_id, user_id) SELECT $2, id, user_id FROM areas WHERE user_id = $1 AND id = ANY($3::uuid[])`, g.AreaIDs},
			{`INSERT INTO weekly_goal_goals (weekly_goal_id, goal_id, area_id, user_id) SELECT $2, id, area_id, user_id FROM goals WHERE user_id = $1 AND id = ANY($3::uuid[])`, g.GoalIDs},
			{`INSERT INTO weekly_goal_actions (weekly_goal_id, action_id, user_id) SELECT $2, id, user_id FROM next_actions WHERE user_id = $1 AND id = ANY($3::uuid[])`, goalActionIDs(g)},
		} {
			if _, err := tx.Exec(ctx, l.sql, userID, id, l.ids); err != nil {
				return fmt.Errorf("vincular meta: %w", err)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("confirmar revisión: %w", err)
	}
	return nil
}

// goalActionIDs son los ids de las acciones de la meta.
func goalActionIDs(g weeklyreview.Goal) []string {
	ids := make([]string, len(g.Actions))
	for i, a := range g.Actions {
		ids[i] = a.ID
	}
	return ids
}

// checkGoalLinks exige que cada id de meta recibido sea de esta revisión y que sus áreas, objetivos y acciones sean del usuario (RN-19), con cada objetivo en un área de su misma meta. Vale cualquier acción propia (hecha, delegada, recordatorio o Algún día): una ya vinculada puede cambiar de tipo y el guardado completo no tiene que empezar a fallar.
// Bloquea con FOR KEY SHARE, en el orden de LinkProject (áreas, objetivos) y antes de tocar las tablas de unión: espera a un borrado o a un cambio de área en curso y los frena hasta el commit. Por eso también se bloquean las áreas y los objetivos que las metas de la semana ya tenían: sin eso, quitar un vínculo mientras su objetivo cambia de área puede trabarse (40P01).
func checkGoalLinks(ctx context.Context, tx pgx.Tx, userID, reviewID string, goals []weeklyreview.Goal) error {
	rows, err := tx.Query(ctx, `SELECT id::text FROM weekly_goals WHERE user_id = $1 AND review_id = $2`, userID, reviewID)
	if err != nil {
		return fmt.Errorf("leer metas: %w", err)
	}
	stored, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("leer metas: %w", err)
	}
	var areas, objectives, actions []string
	for _, g := range goals {
		if g.ID != "" && !slices.Contains(stored, g.ID) {
			return weeklyreview.ErrInvalidGoalID
		}
		areas = append(areas, g.AreaIDs...)
		objectives = append(objectives, g.GoalIDs...)
		actions = append(actions, goalActionIDs(g)...)
	}

	rows, err = tx.Query(ctx, `SELECT id::text FROM areas WHERE user_id = $1 AND (id = ANY($2::uuid[]) OR id IN (SELECT wa.area_id FROM weekly_goal_areas wa JOIN weekly_goals g ON g.id = wa.weekly_goal_id AND g.user_id = wa.user_id WHERE g.user_id = $1 AND g.review_id = $3)) ORDER BY id FOR KEY SHARE`, userID, areas, reviewID)
	if err != nil {
		return fmt.Errorf("bloquear áreas: %w", err)
	}
	ownAreas, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("bloquear áreas: %w", err)
	}
	rows, err = tx.Query(ctx, `SELECT id::text, area_id::text FROM goals WHERE user_id = $1 AND (id = ANY($2::uuid[]) OR id IN (SELECT wg.goal_id FROM weekly_goal_goals wg JOIN weekly_goals g ON g.id = wg.weekly_goal_id AND g.user_id = wg.user_id WHERE g.user_id = $1 AND g.review_id = $3)) ORDER BY id FOR KEY SHARE`, userID, objectives, reviewID)
	if err != nil {
		return fmt.Errorf("bloquear objetivos: %w", err)
	}
	objectiveArea := map[string]string{}
	var id, areaID string
	if _, err := pgx.ForEachRow(rows, []any{&id, &areaID}, func() error { objectiveArea[id] = areaID; return nil }); err != nil {
		return fmt.Errorf("bloquear objetivos: %w", err)
	}
	rows, err = tx.Query(ctx, `SELECT id::text FROM next_actions WHERE user_id = $1 AND id = ANY($2::uuid[]) ORDER BY id FOR KEY SHARE`, userID, actions)
	if err != nil {
		return fmt.Errorf("bloquear acciones: %w", err)
	}
	ownActions, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("bloquear acciones: %w", err)
	}

	for _, g := range goals {
		for _, a := range g.AreaIDs {
			if !slices.Contains(ownAreas, a) {
				return weeklyreview.ErrInvalidGoalAreas
			}
		}
		for _, o := range g.GoalIDs {
			if area, ok := objectiveArea[o]; !ok || !slices.Contains(g.AreaIDs, area) {
				return weeklyreview.ErrInvalidGoalObjectives
			}
		}
		for _, a := range g.Actions {
			if !slices.Contains(ownActions, a.ID) {
				return weeklyreview.ErrInvalidGoalActions
			}
		}
	}
	return nil
}
