package outbound

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
)

// SettingsRepository es el acceso a las preferencias (user_settings). Toda consulta filtra por user_id (RN-19).
type SettingsRepository interface {
	// Get devuelve las preferencias guardadas del usuario, vacías si no hay fila.
	Get(ctx context.Context, userID string) (settings.Settings, error)
	// Save hace upsert de las preferencias del usuario. Un segmento ajeno o inexistente devuelve settings.ErrSegmentNotFound (RN-19).
	Save(ctx context.Context, userID string, s settings.Settings) error
}
