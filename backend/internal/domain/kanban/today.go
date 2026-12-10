package kanban

import (
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
)

// Estados de vencimiento de una acción de "Para hoy" (ADR-0011). La vista solo trae fechas <= hoy, así que "upcoming" no aparece aquí.
const (
	DueNone    = "none"
	DueOverdue = "overdue"
)

// TodayAction es una Acción Siguiente de "Para hoy": la del Kanban (inbox.NextAction, con su ActionDate) más su vencimiento. DueStatus lo pone el app.
type TodayAction struct {
	inbox.NextAction
	DueStatus string
}

// TodayView es la vista "Para hoy": la fecha local del usuario, sus acciones y En Espera (RN-38), ya ordenada.
type TodayView struct {
	Date    string // AAAA-MM-DD
	Actions []TodayAction
	Waiting []WaitingItem
}

// LocalDate devuelve la fecha de calendario AAAA-MM-DD de now en la zona loc. Ese formato se compara en orden cronológico como string.
func LocalDate(now time.Time, loc *time.Location) string {
	return now.In(loc).Format(time.DateOnly)
}

// DueStatus dice si una acción con fecha actionDate (nil si no tiene) está vencida respecto de today. Una fecha de hoy o futura no está vencida: none.
func DueStatus(actionDate *string, today string) string {
	if actionDate != nil && *actionDate < today {
		return DueOverdue
	}
	return DueNone
}
