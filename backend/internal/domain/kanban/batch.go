package kanban

import (
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
)

// Lote de hechas: entre 2 y 10 acciones distintas, todas del contexto "Menos de 10 min" (código de inbox.DefaultContexts).
const (
	minBatchSize   = 2
	maxBatchSize   = 10
	codeUnder10Min = "under_10_min"
)

// ActionSnapshot es lo que el repo lee de una acción para decidir sobre el lote, un movimiento o si una edición ya quedó guardada (RN-60).
type ActionSnapshot struct {
	ID          string
	Done        bool
	ContextCode string
	IsReminder  bool
	ActionDate  *time.Time // inicio del día de action_date; nil sin fecha
	UpdatedAt   time.Time
	Title       string
	Description *string           // nil sin descripción
	Delegation  *inbox.Delegation // nil fuera de Delegar
	ReminderAt  *time.Time        // nil si no es recordatorio
	// WarnBeforeHours solo vale en un recordatorio; el resto guarda el defecto.
	WarnBeforeHours int
}

// ValidateBatchIDs exige entre 2 y 10 ids, sin repetir.
func ValidateBatchIDs(ids []string) error {
	if len(ids) < minBatchSize || len(ids) > maxBatchSize {
		return ErrInvalidBatch
	}
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if _, dup := seen[id]; dup {
			return ErrInvalidBatch
		}
		seen[id] = struct{}{}
	}
	return nil
}

// CheckBatch exige que todas las pedidas se encuentren (ErrNotFound, 404) antes de mirar si son elegibles: no hechas y del contexto "Menos de 10 min" (ErrBatchNotEligible, 422).
func CheckBatch(requested []string, found []ActionSnapshot) error {
	byID := make(map[string]ActionSnapshot, len(found))
	for _, a := range found {
		byID[a.ID] = a
	}
	for _, id := range requested {
		if _, ok := byID[id]; !ok {
			return ErrNotFound
		}
	}
	for _, id := range requested {
		if a := byID[id]; a.Done || a.ContextCode != codeUnder10Min {
			return ErrBatchNotEligible
		}
	}
	return nil
}
