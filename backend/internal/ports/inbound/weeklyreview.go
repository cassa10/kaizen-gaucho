package inbound

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/weeklyreview"
)

// WeeklyReviewInput es el pedido de guardar la revisión de una semana tal como llega del cliente: los siete pasos y las metas completas.
type WeeklyReviewInput struct {
	Checklist weeklyreview.Checklist
	Goals     []weeklyreview.Goal
}

// WeeklyReviewList es la lista de revisiones con las dos semanas editables: la actual y la próxima, AAAA-MM-DD (RN-48, RN-49).
type WeeklyReviewList struct {
	CurrentWeekStart string
	NextWeekStart    string
	Reviews          []weeklyreview.Review // las guardadas, la semana más reciente primero
}

// WeeklyReviews son los casos de uso de la revisión semanal (RN-48 a RN-50). Reciben el user_id del token.
type WeeklyReviews interface {
	// List devuelve las revisiones guardadas del usuario y las semanas actual y próxima según su zona horaria y el día de su Revisión semanal.
	List(ctx context.Context, userID string, currentOnly bool) (WeeklyReviewList, error)
	// Put reemplaza la revisión de la semana que empieza en weekStart (idempotente salvo por el id de las metas enviadas sin id, que reciben uno nuevo en cada guardado) y devuelve la guardada, releída, con los ids de sus metas. Un weekStart mal escrito responde weeklyreview.ErrInvalidWeekStart; si no es la semana actual ni la próxima, weeklyreview.ErrWeekNotEditable. Las metas inválidas responden weeklyreview.ErrTooManyGoals, ErrInvalidGoalTitle, ErrInvalidProgress, ErrInvalidGoalID, ErrInvalidGoalActions, ErrInvalidGoalAreas o ErrInvalidGoalObjectives.
	Put(ctx context.Context, userID, weekStart string, in WeeklyReviewInput) (weeklyreview.Review, error)
}
