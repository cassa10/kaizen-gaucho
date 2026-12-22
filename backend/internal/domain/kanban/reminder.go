package kanban

import (
	"cmp"
	"slices"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
)

// DueUpcoming: el recordatorio entró en su ventana de aviso y todavía no venció (ADR-0011). Solo lo usan los recordatorios.
const DueUpcoming = "upcoming"

// ReminderView es un recordatorio abierto de la lista de recordatorios con su vencimiento. DueStatus lo pone el app.
type ReminderView struct {
	ID              string
	Title           string
	Description     *string
	UpdatedAt       time.Time
	ContextID       string
	SegmentID       string
	ProjectID       *string
	ReminderAt      time.Time
	WarnBeforeHours int
	DueStatus       string
}

// ReminderCounts son los recordatorios abiertos vencidos y próximos del usuario: lo que muestra el ícono de Recordatorios (RN-62).
type ReminderCounts struct {
	Overdue  int
	Upcoming int
}

// ReminderDueStatus: vencido si reminderAt ya pasó; próximo si now llegó a reminderAt menos warnHours horas; si no, none.
func ReminderDueStatus(now, reminderAt time.Time, warnHours int) string {
	switch {
	case reminderAt.Before(now):
		return DueOverdue
	case !now.Before(reminderAt.Add(-time.Duration(warnHours) * time.Hour)):
		return DueUpcoming
	}
	return DueNone
}

// ValidateWarnBeforeHours exige horas de aviso entre 0 y inbox.MaxWarnBeforeHours, inclusive.
func ValidateWarnBeforeHours(h int) error {
	if h < 0 || h > inbox.MaxWarnBeforeHours {
		return ErrInvalidWarnBeforeHours
	}
	return nil
}

var dueRank = map[string]int{DueOverdue: 0, DueUpcoming: 1, DueNone: 2}

// SortReminders ordena por vencimiento (vencidos, próximos, el resto), después por reminderAt y, si empatan, por id para que el orden sea estable.
func SortReminders(rs []ReminderView) {
	slices.SortFunc(rs, func(a, b ReminderView) int {
		return cmp.Or(
			cmp.Compare(dueRank[a.DueStatus], dueRank[b.DueStatus]),
			a.ReminderAt.Compare(b.ReminderAt),
			cmp.Compare(a.ID, b.ID),
		)
	})
}
