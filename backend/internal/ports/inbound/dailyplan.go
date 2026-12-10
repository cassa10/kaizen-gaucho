package inbound

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/dailyplan"
)

// DailyPlanInput es el pedido de guardar el plan de un día tal como llega del cliente: el plan completo. Los ids ya vienen canonizados.
type DailyPlanInput struct {
	RockID       *string
	SecondaryIDs []string
	Ritual       dailyplan.Ritual
}

// DailyPlans son los casos de uso del plan del día (RN-35). Todos reciben el user_id del token y la fecha AAAA-MM-DD del plan.
type DailyPlans interface {
	// Get devuelve el plan del usuario para date, vacío si no hay guardado. Acepta cualquier fecha válida; una mal escrita responde dailyplan.ErrInvalidDate.
	Get(ctx context.Context, userID, date string) (dailyplan.View, error)
	// Put reemplaza el plan del usuario para date (idempotente) y devuelve el plan guardado. Solo hoy o mañana (dailyplan.ErrDateNotEditable); una fecha mal escrita responde dailyplan.ErrInvalidDate. Las reglas del plan responden dailyplan.ErrTooManySecondaries, ErrDuplicateSecondary y ErrRockAsSecondary. Una acción nueva ajena o inexistente responde kanban.ErrNotFound (RN-19); cerrada, recordatorio o delegada, dailyplan.ErrActionNotPlannable.
	Put(ctx context.Context, userID, date string, input DailyPlanInput) (dailyplan.View, error)
}
