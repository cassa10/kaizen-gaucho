package inbound

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
)

// SettingsInput es el pedido de guardar las preferencias tal como llega del cliente: el PUT reemplaza todo. El caso de uso valida la Revisión semanal y el enlace.
type SettingsInput struct {
	DefaultSegmentID *string
	WeeklyReview     *settings.WeeklyReview
	NotebookLMURL    string
	// MaxSecondaries nil conserva el máximo guardado: el PUT sin el campo no lo cambia.
	MaxSecondaries *int
	// Si se omite, se conserva el límite de historial guardado.
	ReviewHistoryWeeks *int
}

// Settings son los casos de uso de las preferencias del usuario (RN-39 y RN-40). Reciben el user_id del token.
type Settings interface {
	// Get devuelve las preferencias del usuario, con todo en nil si no hay nada guardado.
	Get(ctx context.Context, userID string) (settings.Settings, error)
	// Save reemplaza las preferencias y devuelve las guardadas. Una Revisión semanal o un enlace inválidos responden settings.ErrInvalidWeekday, ErrInvalidReviewTime o ErrInvalidNotebookLMURL; un máximo fuera de 0 a 25, settings.ErrInvalidMaxSecondaries; un máximo que deja el plan de hoy o de mañana con más secundarias, settings.ErrPlanExceedsMaxSecondaries; un segmento ajeno o inexistente, settings.ErrSegmentNotFound.
	Save(ctx context.Context, userID string, in SettingsInput) (settings.Settings, error)
}
