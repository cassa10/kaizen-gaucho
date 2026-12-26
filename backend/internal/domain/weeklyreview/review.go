// Package weeklyreview tiene las reglas de la revisión semanal (RN-48 a RN-50): la semana, los ocho pasos y hasta tres metas. Sin imports de infraestructura.
package weeklyreview

import (
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
)

// Checklist son los ocho pasos de la revisión, tildados a mano (RN-49).
type Checklist struct {
	InboxEmpty         bool
	ProjectsNextAction bool
	WaitingReviewed    bool
	RemindersReviewed  *bool // nil: la revisión es anterior al paso
	PausedReviewed     bool
	NotesPlaced        *bool // nil: la revisión es anterior al paso
	GoalsReviewed      bool
	GoalsHaveActions   *bool // nil: la revisión es anterior al paso
}

// GoalAction es una acción siguiente vinculada a una meta. Al guardar solo cuenta el ID.
type GoalAction struct {
	ID           string
	Title        string
	ProjectTitle *string // nil: sin proyecto
	Done         bool    // hecha hasta el último día de la semana de la meta
}

// Goal es una meta de la semana. Progress es un entero de 0 a 100 que la interfaz ya no edita: el avance son las acciones hechas sobre el total (RN-50). ID vacío: meta nueva.
type Goal struct {
	ID       string
	Title    string
	Progress int
	Actions  []GoalAction
	AreaIDs  []string
	GoalIDs  []string // objetivos de esas áreas
}

// ActionsDone cuenta las acciones hechas de la meta.
func (g Goal) ActionsDone() int {
	n := 0
	for _, a := range g.Actions {
		if a.Done {
			n++
		}
	}
	return n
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

// Validate exige hasta tres metas, cada una con título válido como el de una acción (inbox.NormalizeTitle) y avance de 0 a 100 (RN-50). No reescribe los títulos: quien guarda los recorta. Los ids de meta no se repiten y cada lista de vínculos va sin vacíos ni repetidos; los objetivos exigen áreas. Un id "" en una lista es uno que el borde HTTP no pudo canonicalizar.
func Validate(goals []Goal) error {
	if len(goals) > maxGoals {
		return ErrTooManyGoals
	}
	seen := map[string]bool{}
	for _, g := range goals {
		if g.ID != "" {
			if seen[g.ID] {
				return ErrInvalidGoalID
			}
			seen[g.ID] = true
		}
		actionIDs := make([]string, len(g.Actions))
		for i, a := range g.Actions {
			actionIDs[i] = a.ID
		}
		if !distinctIDs(actionIDs) {
			return ErrInvalidGoalActions
		}
		if !distinctIDs(g.AreaIDs) {
			return ErrInvalidGoalAreas
		}
		if !distinctIDs(g.GoalIDs) || len(g.GoalIDs) > 0 && len(g.AreaIDs) == 0 {
			return ErrInvalidGoalObjectives
		}
		if _, err := inbox.NormalizeTitle(g.Title); err != nil {
			return ErrInvalidGoalTitle
		}
		if g.Progress < 0 || g.Progress > 100 {
			return ErrInvalidProgress
		}
	}
	return nil
}

// distinctIDs indica que no hay ids vacíos ni repetidos.
func distinctIDs(ids []string) bool {
	seen := map[string]bool{}
	for _, id := range ids {
		if id == "" || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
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
