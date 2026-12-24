// Package dailyplan tiene las reglas del plan del día (RN-35): una Roca, hasta el máximo de secundarias del usuario y el ritual de la mañana. Sin imports de infraestructura.
package dailyplan

import (
	"slices"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
)

// Ritual son los seis pasos del ritual de la mañana. FreeTime va indentado bajo Calendar en la pantalla: sin Calendar no se puede tildar (Plan.Validate).
type Ritual struct {
	Calendar         bool
	FreeTime         bool
	Inbox            bool
	Waiting          bool
	WeeklyPriorities bool
	NextActions      bool
}

// Plan es el plan guardado de un usuario para una fecha local. ID lo genera la app y el repo lo usa solo al crear: si ya hay plan de esa fecha, conserva el suyo.
type Plan struct {
	ID           string
	Date         string // día local del plan, AAAA-MM-DD (ADR-0015)
	RockID       *string
	SecondaryIDs []string
	Ritual       Ritual
}

// Item es una acción del plan tal como la muestra la pantalla.
type Item struct {
	ID        string
	Title     string
	ContextID string
	Done      bool
	DueStatus string // kanban.DueNone o kanban.DueOverdue
}

// View es el plan con sus acciones: lo que devuelve el GET.
type View struct {
	Date      string
	Rock      *Item
	Secondary []Item
	Ritual    Ritual
}

// Validate exige hasta maxSecondaries secundarias, sin repetir y distintas de la Roca, y que el tiempo libre vaya con el calendario. El plan vacío es válido.
func (p Plan) Validate(maxSecondaries int) error {
	if p.Ritual.FreeTime && !p.Ritual.Calendar {
		return ErrFreeTimeWithoutCalendar
	}
	if len(p.SecondaryIDs) > maxSecondaries {
		return ErrTooManySecondaries
	}
	seen := make(map[string]struct{}, len(p.SecondaryIDs))
	for _, id := range p.SecondaryIDs {
		if p.RockID != nil && id == *p.RockID {
			return ErrRockAsSecondary
		}
		if _, dup := seen[id]; dup {
			return ErrDuplicateSecondary
		}
		seen[id] = struct{}{}
	}
	return nil
}

// ActionIDs son los ids de las acciones del plan: la Roca primero y después las secundarias.
func (p Plan) ActionIDs() []string {
	if p.RockID == nil {
		return p.SecondaryIDs
	}
	return append([]string{*p.RockID}, p.SecondaryIDs...)
}

// AddAction suma la acción al plan (Para hoy y Para mañana, issue #172). Si ya está, no cambia. Con contexto rock y sin Roca, es la Roca; si no, va al final de las secundarias. Sin lugar entre las secundarias, ErrPlanFull y el plan vuelve igual. No toca el slice del receptor.
func (p Plan) AddAction(id string, isRockContext bool, maxSecondaries int) (Plan, error) {
	if slices.Contains(p.ActionIDs(), id) {
		return p, nil
	}
	if isRockContext && p.RockID == nil {
		p.RockID = &id
		return p, nil
	}
	if len(p.SecondaryIDs) >= maxSecondaries {
		return p, ErrPlanFull
	}
	p.SecondaryIDs = append(slices.Clone(p.SecondaryIDs), id)
	return p, nil
}

// RemoveAction quita la acción de la Roca o de las secundarias; si era la Roca, el plan queda sin Roca. Si no está, no cambia. No toca el slice del receptor.
func (p Plan) RemoveAction(id string) Plan {
	if p.RockID != nil && *p.RockID == id {
		p.RockID = nil
	}
	p.SecondaryIDs = slices.DeleteFunc(slices.Clone(p.SecondaryIDs), func(s string) bool { return s == id })
	return p
}

// AddedIDs son las acciones del plan que no estaban en el plan guardado saved, con la Roca primero. Pasar de Roca a secundaria, o al revés, no la vuelve nueva (RN-53).
func (p Plan) AddedIDs(saved Plan) []string {
	savedIDs := saved.ActionIDs()
	var added []string
	for _, id := range p.ActionIDs() {
		if !slices.Contains(savedIDs, id) {
			added = append(added, id)
		}
	}
	return added
}

// CheckPlannable revisa las acciones del plan contra found, las acciones del usuario entre las pedidas (lo ajeno o inexistente no está, RN-19). Primero exige que todas se encuentren (kanban.ErrNotFound) y después que ninguna sea un recordatorio, una delegada ni esté hecha o en Algún día (ErrActionNotPlannable, RN-45). Una hecha o en Algún día que ya estaba en el plan guardado se acepta; una delegada no, guardada o no.
func (p Plan) CheckPlannable(saved Plan, found map[string]inbox.NextAction) error {
	ids := p.ActionIDs()
	for _, id := range ids {
		if _, ok := found[id]; !ok {
			return kanban.ErrNotFound
		}
	}
	savedIDs := saved.ActionIDs()
	for _, id := range ids {
		if a := found[id]; a.IsReminder || a.Delegation != nil || ((a.Done || a.Someday) && !slices.Contains(savedIDs, id)) {
			return ErrActionNotPlannable
		}
	}
	return nil
}

// NewView arma la vista del plan con las acciones de found. Una acción que no está en found se omite. Secondary nunca es nil. Una acción hecha no está vencida aunque su fecha sea anterior a today, la fecha local en loc.
func NewView(p Plan, found map[string]inbox.NextAction, today string, loc *time.Location) View {
	v := View{Date: p.Date, Secondary: []Item{}, Ritual: p.Ritual}
	if p.RockID != nil {
		if a, ok := found[*p.RockID]; ok {
			rock := newItem(a, today, loc)
			v.Rock = &rock
		}
	}
	for _, id := range p.SecondaryIDs {
		if a, ok := found[id]; ok {
			v.Secondary = append(v.Secondary, newItem(a, today, loc))
		}
	}
	return v
}

func newItem(a inbox.NextAction, today string, loc *time.Location) Item {
	due := kanban.DueNone
	if !a.Done {
		due = kanban.DueStatus(a.ActionDate, today, loc)
	}
	return Item{ID: a.ID, Title: a.Title, ContextID: a.ContextID, Done: a.Done, DueStatus: due}
}

// EditableDate exige que date (AAAA-MM-DD) sea hoy o mañana en loc. now es el instante actual.
func EditableDate(date string, now time.Time, loc *time.Location) error {
	if date != kanban.LocalDate(now, loc) && date != kanban.Tomorrow(now, loc) {
		return ErrDateNotEditable
	}
	return nil
}

// ValidateDate exige una fecha de calendario AAAA-MM-DD antes de usarla como clave del plan. El año 0000 lo lee Go pero no es una fecha de calendario: se corta acá y no llega como error 500.
func ValidateDate(raw string) error {
	if t, err := time.Parse(time.DateOnly, raw); err != nil || t.Year() < 1 {
		return ErrInvalidDate
	}
	return nil
}
