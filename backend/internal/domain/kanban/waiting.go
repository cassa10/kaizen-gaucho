package kanban

import (
	"cmp"
	"slices"
	"time"
)

// Kind de un ítem de En Espera: los valores son los de la API.
const (
	WaitingDelegated = "delegated"
	WaitingReminder  = "reminder"
	WaitingWeek      = "week"
	WaitingStale     = "stale"
)

// WaitingItem es un ítem de En Espera en Hoy: una delegada con seguimiento hasta hoy, un recordatorio próximo o vencido (RN-36), o una acción con fecha de esta semana (week) o estancada hace 3 días o más (stale). Kind dice cuál; los campos de la otra clase quedan en nil o en cero. DateKey es el inicio del día local y ordena dentro del grupo: follow_up_date, el día local de reminder_at (la pone el app) o action_date. At es reminder_at y desempata dentro del mismo día; queda en cero para delegadas. DueStatus es none u overdue para una delegada, upcoming u overdue para un recordatorio. Un recordatorio con none no entra: el app lo filtra antes de armar la lista.
type WaitingItem struct {
	ID              string
	Title           string
	ContextID       string
	Kind            string
	DelegatedTo     *string    // solo delegadas
	FollowUpDate    *time.Time // inicio del día local, solo delegadas
	DateKey         time.Time
	At              time.Time  // solo recordatorios
	WarnBeforeHours int        // solo recordatorios
	ActionDate      *time.Time // solo week y stale
	DaysPending     int        // días de calendario desde action_date; solo stale
	Description     *string    // solo week y stale; nil: sin descripción
	UpdatedAt       *time.Time // versión para editarla (RN-60); solo week y stale
	DueStatus       string
}

// waitingRank: vencido primero; upcoming y none van juntos en el resto, que se ordena por fecha clave.
var waitingRank = map[string]int{DueOverdue: 0, DueUpcoming: 1, DueNone: 1}

// SortWaiting ordena En Espera: vencidos primero y después el resto; dentro de cada grupo por DateKey, después por At y, si empatan, por ID.
func SortWaiting(ws []WaitingItem) {
	slices.SortFunc(ws, func(a, b WaitingItem) int {
		return cmp.Or(
			cmp.Compare(waitingRank[a.DueStatus], waitingRank[b.DueStatus]),
			a.DateKey.Compare(b.DateKey),
			a.At.Compare(b.At),
			cmp.Compare(a.ID, b.ID),
		)
	})
}
