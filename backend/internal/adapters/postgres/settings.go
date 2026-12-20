package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SettingsRepository implementa outbound.SettingsRepository sobre user_settings (migraciones 00003, 00004, 00014 y 00031).
type SettingsRepository struct {
	db interface {
		rowQuerier
		Begin(context.Context) (pgx.Tx, error)
		Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	}
}

func NewSettingsRepository(pool *pgxpool.Pool) SettingsRepository {
	return SettingsRepository{db: pool}
}

// La cuenta existe incluso antes de guardar preferencias. FOR NO KEY UPDATE
// excluye a los escritores de planes (FOR SHARE) sin bloquear las FK del usuario.
func (r SettingsRepository) WithPlanLimitLock(ctx context.Context, userID string, fn func(outbound.SettingsTx) error) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("abrir transacción: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE`, userID); err != nil {
		return fmt.Errorf("bloquear máximo de secundarias: %w", err)
	}
	if err := fn(SettingsRepository{db: tx}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Get lee las preferencias del usuario. Sin fila, los límites toman sus valores por defecto. La hora sale como HH:MM.
func (r SettingsRepository) Get(ctx context.Context, userID string) (settings.Settings, error) {
	var st settings.Settings
	var weekday, monthlyDay, monthlyWeekday *int
	var at, monthlyKind, monthlyAt *string
	err := r.db.QueryRow(ctx,
		`SELECT default_segment_id::text, weekly_review_weekday, to_char(weekly_review_time, 'HH24:MI'), notebooklm_url, max_secondaries, review_history_weeks,
 monthly_review_kind, monthly_review_day, monthly_review_weekday, to_char(monthly_review_time, 'HH24:MI') FROM user_settings WHERE user_id = $1`, userID).
		Scan(&st.DefaultSegmentID, &weekday, &at, &st.NotebookLMURL, &st.MaxSecondaries, &st.ReviewHistoryWeeks, &monthlyKind, &monthlyDay, &monthlyWeekday, &monthlyAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return settings.Settings{MaxSecondaries: settings.DefaultMaxSecondaries, ReviewHistoryWeeks: settings.DefaultReviewHistoryWeeks}, nil
	}
	if err != nil {
		return settings.Settings{}, fmt.Errorf("leer preferencias: %w", err)
	}
	if weekday != nil {
		st.WeeklyReview = &settings.WeeklyReview{Weekday: time.Weekday(*weekday), Time: *at}
	}
	// Los CHECK de la migración 00031 garantizan que, con el tipo, vengan sus campos y la hora.
	if monthlyKind != nil {
		m := settings.MonthlyReview{Kind: settings.MonthlyKind(*monthlyKind), Day: monthlyDay, Time: *monthlyAt}
		if monthlyWeekday != nil {
			w := time.Weekday(*monthlyWeekday)
			m.Weekday = &w
		}
		st.MonthlyReview = &m
	}
	return st, nil
}

// Save hace upsert por user_id y solo escribe sus columnas: los filtros del Kanban de la misma fila quedan como estaban. Sin maxSecondaries (nil), max_secondaries queda como estaba: el COALESCE lo lee de la fila ya bloqueada. updated_at lo sella clock_timestamp() al escribir, después de esperar el bloqueo de la fila si ya existía. Un segmento ajeno choca con la FK compuesta (23503): settings.ErrSegmentNotFound (RN-19).
func (r SettingsRepository) Save(ctx context.Context, userID string, s settings.Settings, maxSecondaries, historyWeeks *int) error {
	var weekday *int
	var at *string
	if s.WeeklyReview != nil {
		d := int(s.WeeklyReview.Weekday)
		weekday, at = &d, &s.WeeklyReview.Time
	}
	var monthlyKind, monthlyAt *string
	var monthlyDay, monthlyWeekday *int
	if m := s.MonthlyReview; m != nil {
		k := string(m.Kind)
		monthlyKind, monthlyDay, monthlyAt = &k, m.Day, &m.Time
		if m.Weekday != nil {
			w := int(*m.Weekday)
			monthlyWeekday = &w
		}
	}
	_, err := r.db.Exec(ctx,
		`INSERT INTO user_settings (user_id, default_segment_id, weekly_review_weekday, weekly_review_time, notebooklm_url, max_secondaries, review_history_weeks, monthly_review_kind, monthly_review_day, monthly_review_weekday, monthly_review_time, monthly_review_since)
 VALUES ($1, $2, $3, $4::time, $5, $6, COALESCE($8::smallint, $9), $10, $11, $12, $13::time,
   CASE WHEN $10::text IS NOT NULL THEN
     (SELECT date_trunc('month', clock_timestamp() AT TIME ZONE timezone)::date FROM users WHERE id = $1)
   END)
 ON CONFLICT (user_id) DO UPDATE SET
    default_segment_id = EXCLUDED.default_segment_id,
    weekly_review_weekday = EXCLUDED.weekly_review_weekday,
    weekly_review_time = EXCLUDED.weekly_review_time,
    notebooklm_url = EXCLUDED.notebooklm_url,
    max_secondaries = COALESCE($7, user_settings.max_secondaries),
    review_history_weeks = COALESCE($8, user_settings.review_history_weeks),
    monthly_review_kind = EXCLUDED.monthly_review_kind,
    monthly_review_day = EXCLUDED.monthly_review_day,
    monthly_review_weekday = EXCLUDED.monthly_review_weekday,
    monthly_review_time = EXCLUDED.monthly_review_time,
    monthly_review_since = CASE WHEN EXCLUDED.monthly_review_kind IS NOT NULL THEN
      COALESCE(user_settings.monthly_review_since, EXCLUDED.monthly_review_since)
    END,
    updated_at = clock_timestamp()`,
		userID, s.DefaultSegmentID, weekday, at, s.NotebookLMURL, s.MaxSecondaries, maxSecondaries, historyWeeks, settings.DefaultReviewHistoryWeeks, monthlyKind, monthlyDay, monthlyWeekday, monthlyAt)
	var pgErr *pgconn.PgError
	// Solo la FK de default_segment_id es un segmento ajeno (RN-19). Otra FK rota, como la de user_id, sigue siendo error.
	if errors.As(err, &pgErr) && pgErr.Code == pgForeignKeyViolation && strings.Contains(pgErr.ConstraintName, "default_segment_id") {
		return settings.ErrSegmentNotFound
	}
	if err != nil {
		return fmt.Errorf("guardar preferencias: %w", err)
	}
	return nil
}

// UserTimezone devuelve la zona IANA del usuario (users.timezone), para saber cuáles son hoy y mañana (RN-19: el id sale del token).
func (r SettingsRepository) UserTimezone(ctx context.Context, userID string) (string, error) {
	var tz string
	if err := r.db.QueryRow(ctx, `SELECT timezone FROM users WHERE id = $1`, userID).Scan(&tz); err != nil {
		return "", fmt.Errorf("leer zona horaria: %w", err)
	}
	return tz, nil
}

// PlanSecondaryCount cuenta las acciones secundarias del plan del usuario para date (día local). Sin plan, 0: el count sin GROUP BY siempre devuelve una fila.
func (r SettingsRepository) PlanSecondaryCount(ctx context.Context, userID, date string) (int, error) {
	var n int
	err := r.db.QueryRow(ctx,
		`SELECT count(i.action_id) FROM daily_plans p LEFT JOIN daily_plan_items i ON i.plan_id = p.id AND i.user_id = p.user_id AND i.role = 'secondary' WHERE p.user_id = $1 AND p.plan_date = $2::date`,
		userID, date).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("contar secundarias del plan: %w", err)
	}
	return n, nil
}
