package outbound

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
)

// SettingsRepository es el acceso a las preferencias (user_settings). Toda consulta filtra por user_id (RN-19).
type SettingsRepository interface {
	// Get devuelve las preferencias guardadas del usuario; sin fila, todo en nil y MaxSecondaries en settings.DefaultMaxSecondaries.
	Get(ctx context.Context, userID string) (settings.Settings, error)
	// Save hace upsert de las preferencias del usuario. maxSecondaries nil conserva el máximo guardado; no nil lo fija. En un alta sin fila, el máximo es s.MaxSecondaries. Un segmento ajeno o inexistente devuelve settings.ErrSegmentNotFound (RN-19).
	Save(ctx context.Context, userID string, s settings.Settings, maxSecondaries *int) error
	// UserTimezone devuelve la zona horaria IANA del usuario (users.timezone), para saber cuáles son hoy y mañana.
	UserTimezone(ctx context.Context, userID string) (string, error)
	// PlanSecondaryCount devuelve cuántas acciones secundarias tiene el plan del usuario para date (AAAA-MM-DD, día local). Sin plan, 0.
	PlanSecondaryCount(ctx context.Context, userID, date string) (int, error)
}
