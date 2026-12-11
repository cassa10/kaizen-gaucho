package outbound

import (
	"context"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/dailyplan"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
)

// DailyPlanRepository es el acceso del plan del día. Toda consulta filtra por user_id (RN-19): un recurso ajeno no se encuentra.
type DailyPlanRepository interface {
	// UserTimezone es el mismo contrato que KanbanRepository.UserTimezone: la zona IANA del usuario, o kanban.ErrNotFound si no existe.
	UserTimezone(ctx context.Context, userID string) (string, error)
	// GetPlan devuelve el plan guardado del usuario para date (inicio del día local, ADR-0014) o, si no hay, el plan vacío de esa fecha (Plan{Date: date}).
	GetPlan(ctx context.Context, userID string, date time.Time) (dailyplan.Plan, error)
	// PlanActions devuelve, por id, las Acciones Siguientes del usuario entre ids. Las ajenas o inexistentes no aparecen.
	PlanActions(ctx context.Context, userID string, ids []string) (map[string]inbox.NextAction, error)
	// SavePlan crea o reemplaza el plan del usuario para p.Date, con sus acciones, en una transacción. Devuelve kanban.ErrNotFound si una acción no existe o es de otro usuario (RN-19).
	SavePlan(ctx context.Context, userID string, p dailyplan.Plan) error
}
