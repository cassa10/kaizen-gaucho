package inbound

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
)

// SettingsInput es el pedido de guardar las preferencias tal como llega del cliente: el PUT reemplaza todo. El caso de uso valida las revisiones semanal y mensual y el enlace.
type SettingsInput struct {
	DefaultSegmentID *string
	WeeklyReview     *settings.WeeklyReview
	MonthlyReview    *settings.MonthlyReview
	// SetMonthlyReview en false conserva la Revisión mensual guardada (el PUT omitió el campo); en true la reemplaza por MonthlyReview, y nil la borra.
	SetMonthlyReview bool
	NotebookLMURL    string
	// MaxSecondaries nil conserva el máximo guardado: el PUT sin el campo no lo cambia.
	MaxSecondaries *int
	// Si se omite, se conserva el límite de historial guardado.
	ReviewHistoryWeeks *int
}

// Settings son los casos de uso de las preferencias del usuario (RN-39, RN-40 y RN-58). Reciben el user_id del token.
type Settings interface {
	// Get devuelve las preferencias del usuario, con todo en nil si no hay nada guardado.
	Get(ctx context.Context, userID string) (settings.Settings, error)
	// Save reemplaza las preferencias y devuelve las guardadas. Una Revisión semanal o un enlace inválidos responden settings.ErrInvalidWeekday, ErrInvalidReviewTime o ErrInvalidNotebookLMURL; una Revisión mensual inválida, settings.ErrInvalidMonthlyReview, ErrInvalidMonthlyKind, ErrInvalidMonthlyDay, ErrInvalidMonthlyWeekday o ErrInvalidMonthlyTime; un máximo fuera de 0 a 25, settings.ErrInvalidMaxSecondaries; un máximo que deja el plan de hoy o de mañana con más secundarias, settings.ErrPlanExceedsMaxSecondaries; un segmento ajeno o inexistente, settings.ErrSegmentNotFound.
	Save(ctx context.Context, userID string, in SettingsInput) (settings.Settings, error)
}
