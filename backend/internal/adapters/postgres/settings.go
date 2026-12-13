package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SettingsRepository implementa outbound.SettingsRepository sobre user_settings (migraciones 00003, 00004 y 00014).
type SettingsRepository struct {
	pool *pgxpool.Pool
}

func NewSettingsRepository(pool *pgxpool.Pool) SettingsRepository {
	return SettingsRepository{pool: pool}
}

// Get lee las preferencias del usuario. Sin fila, todo nil. La hora sale como HH:MM.
func (r SettingsRepository) Get(ctx context.Context, userID string) (settings.Settings, error) {
	var st settings.Settings
	var weekday *int
	var at *string
	err := r.pool.QueryRow(ctx,
		`SELECT default_segment_id::text, weekly_review_weekday, to_char(weekly_review_time, 'HH24:MI'), notebooklm_url FROM user_settings WHERE user_id = $1`, userID).
		Scan(&st.DefaultSegmentID, &weekday, &at, &st.NotebookLMURL)
	if errors.Is(err, pgx.ErrNoRows) {
		return settings.Settings{}, nil
	}
	if err != nil {
		return settings.Settings{}, fmt.Errorf("leer preferencias: %w", err)
	}
	if weekday != nil {
		st.WeeklyReview = &settings.WeeklyReview{Weekday: time.Weekday(*weekday), Time: *at}
	}
	return st, nil
}

// Save hace upsert por user_id y solo escribe sus columnas: los filtros del Kanban de la misma fila quedan como estaban. updated_at lo sella clock_timestamp() al escribir, después de esperar el bloqueo de la fila si ya existía. Un segmento ajeno choca con la FK compuesta (23503): settings.ErrSegmentNotFound (RN-19).
func (r SettingsRepository) Save(ctx context.Context, userID string, s settings.Settings) error {
	var weekday *int
	var at *string
	if s.WeeklyReview != nil {
		d := int(s.WeeklyReview.Weekday)
		weekday, at = &d, &s.WeeklyReview.Time
	}
	_, err := r.pool.Exec(ctx,
		`INSERT INTO user_settings (user_id, default_segment_id, weekly_review_weekday, weekly_review_time, notebooklm_url) VALUES ($1, $2, $3, $4::time, $5) ON CONFLICT (user_id) DO UPDATE SET default_segment_id = EXCLUDED.default_segment_id, weekly_review_weekday = EXCLUDED.weekly_review_weekday, weekly_review_time = EXCLUDED.weekly_review_time, notebooklm_url = EXCLUDED.notebooklm_url, updated_at = clock_timestamp()`,
		userID, s.DefaultSegmentID, weekday, at, s.NotebookLMURL)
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
