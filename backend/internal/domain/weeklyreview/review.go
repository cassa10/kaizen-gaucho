// Package weeklyreview tiene las reglas de la revisión semanal (RN-48 a RN-50): la semana, los siete pasos y hasta tres metas. Sin imports de infraestructura.
package weeklyreview

import (
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
)

// Checklist son los siete pasos de la revisión, tildados a mano (RN-49).
type Checklist struct {
	InboxEmpty         bool
	ProjectsNextAction bool
	WaitingReviewed    bool
	RemindersReviewed  *bool // nil: la revisión es anterior al paso
	PausedReviewed     bool
	NotesPlaced        *bool // nil: la revisión es anterior al paso
	GoalsReviewed      bool
}

// Goal es una meta de la semana. Progress es un entero de 0 a 100 que edita el usuario (RN-50).
type Goal struct {
	Title    string
	Progress int
}

// Review es la revisión guardada de un usuario para una semana. ID lo genera la app y el repo lo usa solo al crear.
type Review struct {
	ID        string
	WeekStart string // día local en que empieza la semana, AAAA-MM-DD (RN-48, ADR-0015)
	Checklist Checklist
	Goals     []Goal
}

// maxGoals es el tope de metas de una revisión.
const maxGoals = 3

// Validate exige hasta tres metas, cada una con título válido como el de una acción (inbox.NormalizeTitle) y avance de 0 a 100 (RN-50). No reescribe los títulos: quien guarda los recorta.
func Validate(goals []Goal) error {
	if len(goals) > maxGoals {
		return ErrTooManyGoals
	}
	for _, g := range goals {
		if _, err := inbox.NormalizeTitle(g.Title); err != nil {
			return ErrInvalidGoalTitle
		}
		if g.Progress < 0 || g.Progress > 100 {
			return ErrInvalidProgress
		}
	}
	return nil
}

// day parsea una fecha AAAA-MM-DD en UTC. Las fechas salen de kanban.LocalDate, siempre válidas, así que no hay error que manejar.
func day(s string) time.Time {
	t, _ := time.Parse(time.DateOnly, s)
	return t
}

// WeekStart devuelve el día en que empieza la semana de localDay (AAAA-MM-DD, RN-48). Con weekday, el último día igual o anterior a localDay que cae en ese día de la semana (si localDay lo es, es él mismo). Sin weekday, el lunes (kanban.WeekStart).
func WeekStart(localDay string, weekday *time.Weekday) string {
	if weekday == nil {
		return kanban.WeekStart(localDay)
	}
	t := day(localDay)
	back := (int(t.Weekday()) - int(*weekday) + 7) % 7
	return t.AddDate(0, 0, -back).Format(time.DateOnly)
}

// EditableWeek dice si la semana que empieza en weekStart se puede editar: solo la actual y la próxima, 7 días después (RN-49). Las pasadas son de solo lectura.
func EditableWeek(weekStart, currentWeekStart string) bool {
	return weekStart == currentWeekStart || weekStart == day(currentWeekStart).AddDate(0, 0, 7).Format(time.DateOnly)
}
