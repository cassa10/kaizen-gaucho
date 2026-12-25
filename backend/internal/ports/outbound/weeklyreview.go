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
	// ListReviews devuelve la semana actual o ambas editables y el historial limitado, con sus metas en orden y los vínculos de cada una, la semana más reciente primero. Sin ninguna, una lista vacía.
	ListReviews(ctx context.Context, userID, current, next string, currentOnly bool) ([]weeklyreview.Review, error)
	// Upsert crea o reemplaza la revisión de r.WeekStart con sus metas, en una transacción. r.ID se usa solo al crear: la existente conserva el suyo. Cada meta conserva su ID si es de esa semana (si no, weeklyreview.ErrInvalidGoalID) y recibe uno si llega vacío. Los vínculos ajenos o inexistentes son ErrInvalidGoalAreas, ErrInvalidGoalObjectives o ErrInvalidGoalActions y no se guarda nada.
	Upsert(ctx context.Context, userID string, r weeklyreview.Review) error
}
