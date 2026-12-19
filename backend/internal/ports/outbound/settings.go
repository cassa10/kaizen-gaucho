package outbound

import (
	"context"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/settings"
)

// SettingsRepository es el acceso a las preferencias (user_settings). Toda consulta filtra por user_id (RN-19).
type SettingsRepository interface {
	Get(ctx context.Context, userID string) (settings.Settings, error)
	// WithPlanLimitLock coordina la lectura, validación y escritura con los cambios de plan del usuario (RN-55).
	WithPlanLimitLock(ctx context.Context, userID string, fn func(SettingsTx) error) error
}

// SettingsTx opera dentro de la misma transacción hasta que termina fn.
type SettingsTx interface {
	// Get devuelve las preferencias guardadas del usuario; sin fila, los límites toman sus valores por defecto.
	Get(ctx context.Context, userID string) (settings.Settings, error)
	// Save hace upsert de las preferencias del usuario. Los límites nil conservan sus valores guardados; la Revisión mensual se escribe tal cual viene en s (conservarla es cosa del caso de uso). En un alta sin fila, el máximo es s.MaxSecondaries. Un segmento ajeno o inexistente devuelve settings.ErrSegmentNotFound (RN-19).
	Save(ctx context.Context, userID string, s settings.Settings, maxSecondaries, historyWeeks *int) error
	// UserTimezone devuelve la zona horaria IANA del usuario (users.timezone), para saber cuáles son hoy y mañana.
	UserTimezone(ctx context.Context, userID string) (string, error)
	// PlanSecondaryCount devuelve cuántas acciones secundarias tiene el plan del usuario para date (AAAA-MM-DD, día local). Sin plan, 0.
	PlanSecondaryCount(ctx context.Context, userID, date string) (int, error)
}
