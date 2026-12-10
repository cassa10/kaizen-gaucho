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
)

// WaitingItem es un ítem de En Espera en Hoy: una delegada con seguimiento hasta hoy, o un recordatorio próximo o vencido (RN-36). Kind dice cuál; los campos de la otra clase quedan en nil o en cero. DateKey es AAAA-MM-DD y ordena dentro del grupo: follow_up_date, o la fecha local de reminder_at (la pone el app con LocalDate). At es reminder_at y desempata dentro del mismo día; queda en cero para delegadas. DueStatus es none u overdue para una delegada, upcoming u overdue para un recordatorio. Un recordatorio con none no entra: el app lo filtra antes de armar la lista.
type WaitingItem struct {
	ID              string
	Title           string
	ContextID       string
	Kind            string
	DelegatedTo     *string // solo delegadas
	FollowUpDate    *string // AAAA-MM-DD, solo delegadas
	DateKey         string
	At              time.Time // solo recordatorios
	WarnBeforeHours int       // solo recordatorios
	DueStatus       string
}

// FollowUpDueStatus: una delegada está vencida solo si su seguimiento es anterior a hoy. Igual a hoy es none, sin badge.
func FollowUpDueStatus(today, followUp string) string {
	return DueStatus(&followUp, today)
}

// waitingRank: vencido primero; upcoming y none van juntos en el resto, que se ordena por fecha clave.
var waitingRank = map[string]int{DueOverdue: 0, DueUpcoming: 1, DueNone: 1}

// SortWaiting ordena En Espera: vencidos primero y después el resto; dentro de cada grupo por DateKey, después por At y, si empatan, por ID.
func SortWaiting(ws []WaitingItem) {
	slices.SortFunc(ws, func(a, b WaitingItem) int {
		return cmp.Or(
			cmp.Compare(waitingRank[a.DueStatus], waitingRank[b.DueStatus]),
			cmp.Compare(a.DateKey, b.DateKey),
			a.At.Compare(b.At),
			cmp.Compare(a.ID, b.ID),
		)
	})
}
