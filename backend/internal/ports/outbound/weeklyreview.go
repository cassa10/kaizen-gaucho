package outbound

import (
	"context"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/weeklyreview"
)

// WeeklyReviewRepository es el acceso a la revisión semanal (weekly_reviews y weekly_goals). Toda consulta filtra por user_id (RN-19).
type WeeklyReviewRepository interface {
	// UserTimezone es el mismo contrato que KanbanRepository.UserTimezone: la zona IANA del usuario, o kanban.ErrNotFound si no existe.
	UserTimezone(ctx context.Context, userID string) (string, error)
	// ReviewWeekday devuelve el día de la semana de la Revisión semanal del usuario (user_settings), o nil si no la configuró.
	ReviewWeekday(ctx context.Context, userID string) (*time.Weekday, error)
	// ListReviews devuelve la semana actual o ambas editables y el historial limitado, con sus metas en orden, la semana más reciente primero. Sin ninguna, una lista vacía.
	ListReviews(ctx context.Context, userID, current, next string, currentOnly bool) ([]weeklyreview.Review, error)
	// Upsert crea o reemplaza la revisión de r.WeekStart con sus metas, en una transacción. r.ID se usa solo al crear: la existente conserva el suyo.
	Upsert(ctx context.Context, userID string, r weeklyreview.Review) error
}
