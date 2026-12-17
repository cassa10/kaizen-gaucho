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
	// GetPlan devuelve el plan guardado del usuario para date (día local AAAA-MM-DD, ADR-0015) o, si no hay, el plan vacío de esa fecha (Plan{Date: date}).
	GetPlan(ctx context.Context, userID, date string) (dailyplan.Plan, error)
	// PlanActions devuelve, por id, las Acciones Siguientes del usuario entre ids. Las ajenas o inexistentes no aparecen.
	PlanActions(ctx context.Context, userID string, ids []string) (map[string]inbox.NextAction, error)
	// SavePlan crea o reemplaza el plan del usuario para p.Date, con sus acciones, en una transacción. Revalida el máximo de secundarias bajo bloqueo (RN-55). Las acciones que no estaban en el plan guardado (p.AddedIDs) quedan con action_date = actionDate, el inicio de p.Date en la zona del usuario (RN-53, ADR-0014). Devuelve kanban.ErrNotFound si una acción no existe o es de otro usuario (RN-19).
	SavePlan(ctx context.Context, userID string, p dailyplan.Plan, actionDate time.Time) error
	// MaxSecondaries devuelve el tope de acciones secundarias del usuario (user_settings.max_secondaries), o settings.DefaultMaxSecondaries si no tiene preferencias guardadas.
	MaxSecondaries(ctx context.Context, userID string) (int, error)
}
