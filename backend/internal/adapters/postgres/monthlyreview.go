package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/app/monthlyreview"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type MonthlyReviewRepository struct {
	pool *pgxpool.Pool
}

func NewMonthlyReviewRepository(pool *pgxpool.Pool) MonthlyReviewRepository {
	return MonthlyReviewRepository{pool: pool}
}

func (r MonthlyReviewRepository) Schedule(ctx context.Context, userID string) (monthlyreview.Schedule, error) {
	var schedule monthlyreview.Schedule
	var kind, at *string
	var day, weekday *int
	var since *time.Time
	err := r.pool.QueryRow(ctx, `
 SELECT u.timezone, s.monthly_review_kind, s.monthly_review_day, s.monthly_review_weekday,
        to_char(s.monthly_review_time, 'HH24:MI'), s.monthly_review_since
 FROM users u LEFT JOIN user_settings s ON s.user_id = u.id
 WHERE u.id = $1`, userID).Scan(&schedule.Timezone, &kind, &day, &weekday, &at, &since)
	if errors.Is(err, pgx.ErrNoRows) {
		return schedule, identidad.ErrNotFound
	}
	if err != nil {
		return schedule, fmt.Errorf("leer agenda mensual: %w", err)
	}
	if kind != nil && since != nil {
		schedule.Since = *since
		schedule.Rule = &settings.MonthlyReview{Kind: settings.MonthlyKind(*kind), Day: day, Time: *at}
		if weekday != nil {
			w := time.Weekday(*weekday)
			schedule.Rule.Weekday = &w
		}
	}
	return schedule, nil
}

func (r MonthlyReviewRepository) Reviews(ctx context.Context, userID string) ([]monthlyreview.Review, error) {
	rows, err := r.pool.Query(ctx, `
 SELECT to_char(month_start, 'YYYY-MM-DD'), steps_completed
 FROM monthly_reviews WHERE user_id = $1`, userID)
	if err != nil {
		return nil, fmt.Errorf("listar revisiones mensuales: %w", err)
	}
	reviews, err := pgx.CollectRows(rows, pgx.RowToStructByPos[monthlyreview.Review])
	if err != nil {
		return nil, fmt.Errorf("leer revisiones mensuales: %w", err)
	}
	return reviews, nil
}

func (r MonthlyReviewRepository) Advance(ctx context.Context, userID string, review monthlyreview.Review) (monthlyreview.Review, error) {
	// Dos pestañas o el reintento de un guardado nunca pisan un avance mayor.
	err := r.pool.QueryRow(ctx, `
 INSERT INTO monthly_reviews (user_id, month_start, steps_completed) VALUES ($1, $2::date, $3)
 ON CONFLICT (user_id, month_start) DO UPDATE
 SET steps_completed = GREATEST(monthly_reviews.steps_completed, EXCLUDED.steps_completed)
 RETURNING steps_completed`, userID, review.MonthStart, review.StepsCompleted).Scan(&review.StepsCompleted)
	if err != nil {
		return monthlyreview.Review{}, fmt.Errorf("guardar avance mensual: %w", err)
	}
	return review, nil
}
