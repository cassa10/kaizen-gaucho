package dailyplan

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
)

// ba es UTC-3 fijo para el test: la zona real llega como IANA y la carga app.
var ba = time.FixedZone("UTC-3", -3*60*60)

func ptr(s string) *string { return &s }

// midnight es la medianoche de y-m-d en ba: el inicio del día local, como lo guarda el app.
func midnight(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, ba) }

func datePtr(d time.Time) *time.Time { return &d }

// El plan vacío, con o sin Roca, y hasta dos secundarias distintas de la Roca son válidos.
func TestValidateAcceptsValidPlans(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		plan Plan
	}{
		{name: "vacío", plan: Plan{}},
		{name: "solo Roca", plan: Plan{RockID: ptr("a")}},
		{name: "Roca y una secundaria", plan: Plan{RockID: ptr("a"), SecondaryIDs: []string{"b"}}},
		{name: "Roca y dos secundarias", plan: Plan{RockID: ptr("a"), SecondaryIDs: []string{"b", "c"}}},
		{name: "secundarias sin Roca", plan: Plan{SecondaryIDs: []string{"b", "c"}}},
		{name: "calendario sin tiempo libre", plan: Plan{Ritual: Ritual{Calendar: true}}},
		{name: "calendario con tiempo libre", plan: Plan{Ritual: Ritual{Calendar: true, FreeTime: true}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := tt.plan.Validate(2); err != nil {
				t.Fatalf("Validate = %v, want nil", err)
			}
		})
	}
}

// Una tercera secundaria, una secundaria repetida, la Roca entre las secundarias o el tiempo libre sin calendario se rechazan.
func TestValidateRejectsInvalidPlans(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		plan Plan
		want error
	}{
		{name: "tres secundarias", plan: Plan{RockID: ptr("a"), SecondaryIDs: []string{"b", "c", "d"}}, want: ErrTooManySecondaries},
		{name: "secundaria repetida", plan: Plan{RockID: ptr("a"), SecondaryIDs: []string{"b", "b"}}, want: ErrDuplicateSecondary},
		{name: "Roca entre las secundarias", plan: Plan{RockID: ptr("a"), SecondaryIDs: []string{"b", "a"}}, want: ErrRockAsSecondary},
		{name: "tiempo libre sin calendario", plan: Plan{Ritual: Ritual{FreeTime: true}}, want: ErrFreeTimeWithoutCalendar},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := tt.plan.Validate(2); !errors.Is(err, tt.want) {
				t.Fatalf("Validate = %v, want %v", err, tt.want)
			}
		})
	}
}

// ActionIDs lista la Roca primero y después las secundarias; sin Roca, solo las secundarias.
func TestActionIDs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		plan Plan
		want []string
	}{
		{name: "vacío", plan: Plan{}, want: nil},
		{name: "solo secundarias", plan: Plan{SecondaryIDs: []string{"b", "c"}}, want: []string{"b", "c"}},
		{name: "Roca primero", plan: Plan{RockID: ptr("a"), SecondaryIDs: []string{"b", "c"}}, want: []string{"a", "b", "c"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.plan.ActionIDs(); !slices.Equal(got, tt.want) {
				t.Fatalf("ActionIDs = %v, want %v", got, tt.want)
			}
		})
	}
}

// Solo se edita el plan de hoy y el de mañana, en la zona del usuario.
func TestEditableDate(t *testing.T) {
	t.Parallel()
	santiago, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		date string
		now  time.Time
		loc  *time.Location // nil es ba
		want error
	}{
		{name: "hoy", date: "2026-12-08", now: time.Date(2026, 12, 8, 9, 0, 0, 0, ba)},
		{name: "mañana", date: "2026-12-09", now: time.Date(2026, 12, 8, 9, 0, 0, 0, ba)},
		{name: "ayer", date: "2026-12-07", now: time.Date(2026, 12, 8, 9, 0, 0, 0, ba), want: ErrDateNotEditable},
		{name: "pasado mañana", date: "2026-12-10", now: time.Date(2026, 12, 8, 9, 0, 0, 0, ba), want: ErrDateNotEditable},
		{name: "mañana cruza el año", date: "2027-01-01", now: time.Date(2026, 12, 31, 23, 0, 0, 0, ba)},
		{name: "pasado mañana cruza el año", date: "2027-01-02", now: time.Date(2026, 12, 31, 23, 0, 0, 0, ba), want: ErrDateNotEditable},
		// Santiago salta de 00:00 a 01:00 el 6/9/2026: sumarle un día a la hora local (AddDate) da las 00:30 del 6, que no existe, y cae en el 5.
		{name: "mañana con el cambio horario a la medianoche", date: "2026-09-06", now: time.Date(2026, 9, 5, 0, 30, 0, 0, santiago), loc: santiago},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			loc := tt.loc
			if loc == nil {
				loc = ba
			}
			if err := EditableDate(tt.date, tt.now, loc); !errors.Is(err, tt.want) {
				t.Fatalf("EditableDate(%s) = %v, want %v", tt.name, err, tt.want)
			}
		})
	}
}

// ValidateDate pide una fecha de calendario AAAA-MM-DD existente. El año 0000 lo acepta Go pero no es una fecha de calendario.
func TestValidateDate(t *testing.T) {
	t.Parallel()
	if err := ValidateDate("2026-12-09"); err != nil {
		t.Fatalf("ValidateDate válida = %v, want nil", err)
	}
	for _, raw := range []string{"", "hoy", "2026-13-01", "2026-02-30", "2026-1-5", "2026-12-09T00:00:00Z", "0000-01-01"} {
		if err := ValidateDate(raw); !errors.Is(err, ErrInvalidDate) {
			t.Fatalf("ValidateDate(%q) = %v, want ErrInvalidDate", raw, err)
		}
	}
}

// Para cada acción del plan: ajena o inexistente es ErrNotFound; cerrada, en Algún día (RN-45), recordatorio o delegada, ErrActionNotPlannable; una que ya estaba en el plan guardado se acepta aunque esté hecha o en Algún día.
func TestCheckPlannable(t *testing.T) {
	t.Parallel()
	found := map[string]inbox.NextAction{
		"open":     {ID: "open"},
		"done":     {ID: "done", Done: true},
		"someday":  {ID: "someday", Someday: true},
		"reminder": {ID: "reminder", IsReminder: true},
		"delegada": {ID: "delegada", Delegation: &inbox.Delegation{To: "Ana", FollowUp: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)}},
	}
	tests := []struct {
		name  string
		plan  Plan
		saved Plan
		want  error
	}{
		{name: "vacío", plan: Plan{}},
		{name: "abierta", plan: Plan{RockID: ptr("open")}},
		{name: "ausente del mapa", plan: Plan{RockID: ptr("ajena")}, want: kanban.ErrNotFound},
		{name: "secundaria ausente", plan: Plan{SecondaryIDs: []string{"open", "ajena"}}, want: kanban.ErrNotFound},
		{name: "hecha", plan: Plan{RockID: ptr("done")}, want: ErrActionNotPlannable},
		{name: "Algún día como Roca", plan: Plan{RockID: ptr("someday")}, want: ErrActionNotPlannable},
		{name: "Algún día como secundaria", plan: Plan{SecondaryIDs: []string{"open", "someday"}}, want: ErrActionNotPlannable},
		{name: "Algún día ya guardada como Roca", plan: Plan{RockID: ptr("someday")}, saved: Plan{RockID: ptr("someday")}},
		{name: "Algún día ya guardada como secundaria", plan: Plan{SecondaryIDs: []string{"someday"}}, saved: Plan{SecondaryIDs: []string{"someday"}}},
		{name: "recordatorio", plan: Plan{SecondaryIDs: []string{"reminder"}}, want: ErrActionNotPlannable},
		{name: "delegada", plan: Plan{SecondaryIDs: []string{"delegada"}}, want: ErrActionNotPlannable},
		{name: "una delegada nunca se acepta, ni ya guardada", plan: Plan{RockID: ptr("delegada")}, saved: Plan{RockID: ptr("delegada")}, want: ErrActionNotPlannable},
		{name: "ausente gana a hecha, aunque venga después", plan: Plan{RockID: ptr("done"), SecondaryIDs: []string{"ajena"}}, want: kanban.ErrNotFound},
		{name: "hecha ya guardada como Roca", plan: Plan{RockID: ptr("done")}, saved: Plan{RockID: ptr("done")}},
		{name: "hecha ya guardada como secundaria", plan: Plan{SecondaryIDs: []string{"done"}}, saved: Plan{SecondaryIDs: []string{"done"}}},
		{name: "un recordatorio nunca se acepta, ni ya guardado", plan: Plan{SecondaryIDs: []string{"reminder"}}, saved: Plan{SecondaryIDs: []string{"reminder"}}, want: ErrActionNotPlannable},
		{name: "ya guardada ajena sigue siendo ErrNotFound", plan: Plan{RockID: ptr("ajena")}, saved: Plan{RockID: ptr("ajena")}, want: kanban.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := tt.plan.CheckPlannable(tt.saved, found); !errors.Is(err, tt.want) {
				t.Fatalf("CheckPlannable = %v, want %v", err, tt.want)
			}
		})
	}
}

// NewView pone la Roca y las secundarias con título, estado y vencimiento. La hecha no está vencida aunque su fecha sea anterior a hoy.
func TestNewViewEnrichesItems(t *testing.T) {
	t.Parallel()
	found := map[string]inbox.NextAction{
		"rock":    {ID: "rock", Title: "Roca", Done: true, ActionDate: datePtr(midnight(2026, 12, 1))},
		"vieja":   {ID: "vieja", Title: "Vieja", ActionDate: datePtr(midnight(2026, 12, 7))},
		"hoy":     {ID: "hoy", Title: "De hoy", ContextID: "ctx", ActionDate: datePtr(midnight(2026, 12, 8))},
		"nofecha": {ID: "nofecha", Title: "Sin fecha"},
	}
	plan := Plan{Date: "2026-12-09", RockID: ptr("rock"), SecondaryIDs: []string{"vieja", "hoy"}, Ritual: Ritual{Calendar: true, NextActions: true}}
	got := NewView(plan, found, "2026-12-08", ba)
	want := View{
		Date:      "2026-12-09",
		Rock:      &Item{ID: "rock", Title: "Roca", Done: true, DueStatus: kanban.DueNone},
		Secondary: []Item{{ID: "vieja", Title: "Vieja", DueStatus: kanban.DueOverdue}, {ID: "hoy", Title: "De hoy", ContextID: "ctx", DueStatus: kanban.DueNone}},
		Ritual:    Ritual{Calendar: true, NextActions: true},
	}
	if got.Date != want.Date || got.Ritual != want.Ritual || got.Rock == nil || *got.Rock != *want.Rock || !slices.Equal(got.Secondary, want.Secondary) {
		t.Fatalf("NewView = %+v (Rock %+v), want %+v (Rock %+v)", got, got.Rock, want, want.Rock)
	}
	// Una acción sin fecha no está vencida.
	if v := NewView(Plan{SecondaryIDs: []string{"nofecha"}}, found, "2026-12-08", ba); v.Secondary[0].DueStatus != kanban.DueNone {
		t.Fatalf("sin fecha = %q, want none", v.Secondary[0].DueStatus)
	}
}

// El plan vacío da Roca nula y secundarias en lista vacía, no nula (el JSON lleva [] y no null).
func TestNewViewEmptyPlan(t *testing.T) {
	t.Parallel()
	got := NewView(Plan{Date: "2026-12-09"}, nil, "2026-12-08", ba)
	if got.Date != "2026-12-09" || got.Rock != nil || got.Secondary == nil || len(got.Secondary) != 0 || got.Ritual != (Ritual{}) {
		t.Fatalf("NewView vacío = %+v, want fecha, sin Roca, secundarias [] y ritual en falso", got)
	}
}

// AddedIDs son las acciones del plan que no estaban en el plan guardado, con la Roca primero. Cambiar de rol (Roca a secundaria o al revés) no las vuelve nuevas.
func TestAddedIDs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		plan  Plan
		saved Plan
		want  []string
	}{
		{name: "plan vacío", plan: Plan{}, saved: Plan{RockID: ptr("a")}, want: nil},
		{name: "sin plan guardado todas son nuevas", plan: Plan{RockID: ptr("a"), SecondaryIDs: []string{"b", "c"}}, saved: Plan{}, want: []string{"a", "b", "c"}},
		{name: "las que ya estaban no son nuevas", plan: Plan{RockID: ptr("a"), SecondaryIDs: []string{"b", "c"}}, saved: Plan{RockID: ptr("a"), SecondaryIDs: []string{"c"}}, want: []string{"b"}},
		{name: "cambiar de rol no es nueva", plan: Plan{RockID: ptr("b"), SecondaryIDs: []string{"a"}}, saved: Plan{RockID: ptr("a"), SecondaryIDs: []string{"b"}}, want: nil},
		{name: "sacar una no agrega nada", plan: Plan{SecondaryIDs: []string{"b"}}, saved: Plan{RockID: ptr("a"), SecondaryIDs: []string{"b"}}, want: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.plan.AddedIDs(tt.saved); !slices.Equal(got, tt.want) {
				t.Fatalf("AddedIDs = %q, want %q", got, tt.want)
			}
		})
	}
}

// Una acción que ya no está entre las encontradas (se borró entre las dos lecturas) se omite.
func TestNewViewSkipsMissingActions(t *testing.T) {
	t.Parallel()
	found := map[string]inbox.NextAction{"b": {ID: "b", Title: "B"}}
	got := NewView(Plan{RockID: ptr("a"), SecondaryIDs: []string{"b", "c"}}, found, "2026-12-08", ba)
	if got.Rock != nil || len(got.Secondary) != 1 || got.Secondary[0].ID != "b" {
		t.Fatalf("NewView = %+v, want sin Roca y solo la secundaria b", got)
	}
}

// El tope lo pone el usuario: con cinco, cinco secundarias son válidas y seis no; con cero, ninguna.
func TestValidateUsesUserMax(t *testing.T) {
	t.Parallel()
	five := Plan{SecondaryIDs: []string{"a", "b", "c", "d", "e"}}
	if err := five.Validate(5); err != nil {
		t.Fatalf("Validate(5) con cinco = %v, want nil", err)
	}
	if err := five.Validate(4); !errors.Is(err, ErrTooManySecondaries) {
		t.Fatalf("Validate(4) con cinco = %v, want ErrTooManySecondaries", err)
	}
	if err := (Plan{SecondaryIDs: []string{"a"}}).Validate(0); !errors.Is(err, ErrTooManySecondaries) {
		t.Fatalf("Validate(0) con una = %v, want ErrTooManySecondaries", err)
	}
	if err := (Plan{RockID: ptr("r")}).Validate(0); err != nil {
		t.Fatalf("Validate(0) solo Roca = %v, want nil", err)
	}
}

// AddAction: ya en el plan no cambia; contexto rock sin Roca es la Roca (aunque el máximo sea 0); si no, secundaria hasta el máximo; lleno devuelve ErrPlanFull y el plan igual.
func TestAddAction(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		plan    Plan
		id      string
		isRock  bool
		max     int
		want    Plan
		wantErr error
	}{
		{name: "plan vacío, contexto normal: secundaria", plan: Plan{}, id: "a", max: 5, want: Plan{SecondaryIDs: []string{"a"}}},
		{name: "contexto rock sin Roca: es la Roca", plan: Plan{SecondaryIDs: []string{"b"}}, id: "a", isRock: true, max: 5, want: Plan{RockID: ptr("a"), SecondaryIDs: []string{"b"}}},
		{name: "contexto rock con Roca: secundaria", plan: Plan{RockID: ptr("r")}, id: "a", isRock: true, max: 5, want: Plan{RockID: ptr("r"), SecondaryIDs: []string{"a"}}},
		{name: "contexto rock con máximo 0 y sin Roca: es la Roca", plan: Plan{}, id: "a", isRock: true, max: 0, want: Plan{RockID: ptr("a")}},
		{name: "ya es la Roca: no cambia", plan: Plan{RockID: ptr("a")}, id: "a", max: 5, want: Plan{RockID: ptr("a")}},
		{name: "ya es secundaria: no cambia, aunque el plan esté lleno", plan: Plan{SecondaryIDs: []string{"a", "b"}}, id: "a", max: 2, want: Plan{SecondaryIDs: []string{"a", "b"}}},
		{name: "lleno de secundarias: ErrPlanFull", plan: Plan{RockID: ptr("r"), SecondaryIDs: []string{"b", "c"}}, id: "a", max: 2, want: Plan{RockID: ptr("r"), SecondaryIDs: []string{"b", "c"}}, wantErr: ErrPlanFull},
		{name: "máximo 0 y contexto normal: ErrPlanFull", plan: Plan{}, id: "a", max: 0, wantErr: ErrPlanFull},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := tt.plan.AddAction(tt.id, tt.isRock, tt.max)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("AddAction err = %v, want %v", err, tt.wantErr)
			}
			if !samePlan(got, tt.want) {
				t.Fatalf("AddAction = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// AddAction no escribe en el slice del plan original: el receptor queda como estaba.
func TestAddActionDoesNotMutateReceiver(t *testing.T) {
	t.Parallel()
	base := make([]string, 1, 4)
	base[0] = "b"
	plan := Plan{SecondaryIDs: base}
	if _, err := plan.AddAction("a", false, 5); err != nil {
		t.Fatalf("AddAction: %v", err)
	}
	if len(plan.SecondaryIDs) != 1 || plan.SecondaryIDs[0] != "b" || plan.RockID != nil {
		t.Fatalf("el receptor cambió: %+v", plan)
	}
}

// RemoveAction: quita la Roca (el plan queda sin Roca) o una secundaria; una acción ausente no cambia nada. No escribe en el slice del original.
func TestRemoveAction(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		plan Plan
		id   string
		want Plan
	}{
		{name: "quita la Roca", plan: Plan{RockID: ptr("a"), SecondaryIDs: []string{"b"}}, id: "a", want: Plan{SecondaryIDs: []string{"b"}}},
		{name: "quita una secundaria", plan: Plan{RockID: ptr("a"), SecondaryIDs: []string{"b", "c"}}, id: "b", want: Plan{RockID: ptr("a"), SecondaryIDs: []string{"c"}}},
		{name: "acción ausente: no cambia", plan: Plan{RockID: ptr("a"), SecondaryIDs: []string{"b"}}, id: "z", want: Plan{RockID: ptr("a"), SecondaryIDs: []string{"b"}}},
		{name: "plan vacío", plan: Plan{}, id: "a", want: Plan{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.plan.RemoveAction(tt.id); !samePlan(got, tt.want) {
				t.Fatalf("RemoveAction = %+v, want %+v", got, tt.want)
			}
		})
	}
	original := Plan{SecondaryIDs: []string{"b", "c"}}
	_ = original.RemoveAction("b")
	if !slices.Equal(original.SecondaryIDs, []string{"b", "c"}) {
		t.Fatalf("RemoveAction tocó el original: %v", original.SecondaryIDs)
	}
}

// samePlan compara la Roca y las secundarias; nil y lista vacía son iguales.
func samePlan(a, b Plan) bool {
	if (a.RockID == nil) != (b.RockID == nil) || (a.RockID != nil && *a.RockID != *b.RockID) {
		return false
	}
	return slices.Equal(a.SecondaryIDs, b.SecondaryIDs)
}
