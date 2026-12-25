package kanban

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
)

func distinctIDs(n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = "act-" + string(rune('a'+i))
	}
	return ids
}

func TestValidateContextName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr error
	}{
		{name: "recorta espacios", in: "  Casa de mamá  ", want: "Casa de mamá"},
		{name: "vacío", in: "", wantErr: ErrInvalidContextName},
		{name: "solo espacios", in: " \t ", wantErr: ErrInvalidContextName},
		{name: "NUL solo", in: "\x00", wantErr: ErrInvalidContextName},
		{name: "NUL al final", in: "Casa\x00", wantErr: ErrInvalidContextName},
		{name: "60 puntos de código se aceptan", in: strings.Repeat("ñ", 60), want: strings.Repeat("ñ", 60)},
		{name: "61 puntos de código se rechazan", in: strings.Repeat("ñ", 61), wantErr: ErrInvalidContextName},
		{name: "los espacios de los extremos no cuentan", in: " " + strings.Repeat("a", 60) + " ", want: strings.Repeat("a", 60)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ValidateContextName(tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestValidateContextColor(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"red", "green", "yellow", "celeste", "violet", "leather", "stone"} {
		got, err := ValidateContextColor(key)
		if err != nil || string(got) != key {
			t.Fatalf("ValidateContextColor(%q) = %q, %v; want la misma clave", key, got, err)
		}
	}
	for _, raw := range []string{"", "RED", " red", "#ff0000", "blue", "stone\x00"} {
		if _, err := ValidateContextColor(raw); !errors.Is(err, ErrInvalidContextColor) {
			t.Fatalf("ValidateContextColor(%q) err = %v, want ErrInvalidContextColor", raw, err)
		}
	}
}

func TestValidateSegmentName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr error
	}{
		{name: "recorta espacios", in: "  Laboral  ", want: "Laboral"},
		{name: "vacío", in: "", wantErr: ErrInvalidSegmentName},
		{name: "solo espacios", in: " \t ", wantErr: ErrInvalidSegmentName},
		{name: "NUL al final", in: "Casa\x00", wantErr: ErrInvalidSegmentName},
		{name: "60 puntos de código se aceptan", in: strings.Repeat("ñ", 60), want: strings.Repeat("ñ", 60)},
		{name: "61 puntos de código se rechazan", in: strings.Repeat("ñ", 61), wantErr: ErrInvalidSegmentName},
		{name: "los espacios de los extremos no cuentan", in: " " + strings.Repeat("a", 60) + " ", want: strings.Repeat("a", 60)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ValidateSegmentName(tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestValidateProjectTitle(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr error
	}{
		{name: "recorta espacios", in: "  Renovar licencia  ", want: "Renovar licencia"},
		{name: "vacío", in: "", wantErr: ErrInvalidProjectTitle},
		{name: "solo espacios", in: " \t ", wantErr: ErrInvalidProjectTitle},
		{name: "NUL al final", in: "Casa\x00", wantErr: ErrInvalidProjectTitle},
		{name: "200 puntos de código se aceptan", in: strings.Repeat("ñ", 200), want: strings.Repeat("ñ", 200)},
		{name: "201 puntos de código se rechazan", in: strings.Repeat("ñ", 201), wantErr: ErrInvalidProjectTitle},
		{name: "los espacios de los extremos no cuentan", in: " " + strings.Repeat("a", 200) + " ", want: strings.Repeat("a", 200)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ValidateProjectTitle(tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// Al crear solo se admiten active y future: completed y archived se cierran desde la gestión (RN-30).
func TestParseNewProjectStatus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in      string
		want    inbox.ProjectStatus
		wantErr error
	}{
		{in: "", wantErr: ErrInvalidProjectStatus},
		{in: "active", want: inbox.ProjectActive},
		{in: "future", want: inbox.ProjectFuture},
		{in: "paused", wantErr: ErrInvalidProjectStatus},
		{in: "completed", wantErr: ErrInvalidProjectStatus},
		{in: "archived", wantErr: ErrInvalidProjectStatus},
		{in: "otro", wantErr: ErrInvalidProjectStatus},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()
			got, err := ParseNewProjectStatus(tt.in)
			if !errors.Is(err, tt.wantErr) || got != tt.want {
				t.Fatalf("got %q, %v; want %q, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestParseProjectStatusFilter(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in      string
		want    inbox.ProjectStatus
		wantErr error
	}{
		{in: "active", want: inbox.ProjectActive},
		{in: "paused", want: inbox.ProjectPaused},
		{in: "future", want: inbox.ProjectFuture},
		{in: "completed", want: inbox.ProjectCompleted},
		{in: "archived", want: inbox.ProjectArchived},
		{in: "", wantErr: ErrInvalidProjectStatus},
		{in: "Active", wantErr: ErrInvalidProjectStatus},
		{in: "otro", wantErr: ErrInvalidProjectStatus},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()
			got, err := ParseProjectStatusFilter(tt.in)
			if !errors.Is(err, tt.wantErr) || got != tt.want {
				t.Fatalf("got %q, %v; want %q, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestIsClosing(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   inbox.ProjectStatus
		want bool
	}{
		{in: inbox.ProjectActive, want: false},
		{in: inbox.ProjectPaused, want: false},
		{in: inbox.ProjectFuture, want: false},
		{in: inbox.ProjectCompleted, want: true},
		{in: inbox.ProjectArchived, want: true},
	}
	for _, tt := range tests {
		t.Run(string(tt.in), func(t *testing.T) {
			t.Parallel()
			if got := IsClosing(tt.in); got != tt.want {
				t.Fatalf("IsClosing(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

// Una acción nueva reactiva un proyecto En Pausa (RN-46); los demás estados no cambian.
func TestStatusAfterNewAction(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   inbox.ProjectStatus
		want inbox.ProjectStatus
	}{
		{in: inbox.ProjectPaused, want: inbox.ProjectActive},
		{in: inbox.ProjectActive, want: inbox.ProjectActive},
		{in: inbox.ProjectFuture, want: inbox.ProjectFuture},
		{in: inbox.ProjectCompleted, want: inbox.ProjectCompleted},
		{in: inbox.ProjectArchived, want: inbox.ProjectArchived},
	}
	for _, tt := range tests {
		t.Run(string(tt.in), func(t *testing.T) {
			t.Parallel()
			if got := StatusAfterNewAction(tt.in); got != tt.want {
				t.Fatalf("StatusAfterNewAction(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// Cerrar con acciones abiertas exige confirmación (RN-31). Un destino que no cierra ignora la confirmación.
func TestCheckClosure(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		target      inbox.ProjectStatus
		openActions int
		closeOpen   bool
		wantErr     bool
	}{
		{name: "completed con abiertas sin confirmar", target: inbox.ProjectCompleted, openActions: 2, wantErr: true},
		{name: "archived con abiertas sin confirmar", target: inbox.ProjectArchived, openActions: 2, wantErr: true},
		{name: "completed con abiertas confirmado", target: inbox.ProjectCompleted, openActions: 2, closeOpen: true},
		{name: "archived con abiertas confirmado", target: inbox.ProjectArchived, openActions: 2, closeOpen: true},
		{name: "completed sin abiertas", target: inbox.ProjectCompleted},
		{name: "archived sin abiertas", target: inbox.ProjectArchived},
		{name: "active con abiertas sin confirmar", target: inbox.ProjectActive, openActions: 2},
		{name: "active con abiertas confirmado", target: inbox.ProjectActive, openActions: 2, closeOpen: true},
		{name: "future con abiertas sin confirmar", target: inbox.ProjectFuture, openActions: 2},
		{name: "future con abiertas confirmado", target: inbox.ProjectFuture, openActions: 2, closeOpen: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := CheckClosure(tt.target, tt.openActions, tt.closeOpen)
			if !tt.wantErr {
				if err != nil {
					t.Fatalf("err = %v, want nil", err)
				}
				return
			}
			var open OpenActionsError
			if !errors.As(err, &open) || open.Count != tt.openActions {
				t.Fatalf("err = %v, want OpenActionsError{Count: %d}", err, tt.openActions)
			}
		})
	}
}

// El check de cobertura exige que el método Error también se pruebe (100 % por función).
func TestOpenActionsErrorMessage(t *testing.T) {
	t.Parallel()
	if got := (OpenActionsError{Count: 2}).Error(); !strings.Contains(got, "acciones abiertas") {
		t.Fatalf("Error() = %q, want mensaje de acciones abiertas", got)
	}
}

func TestNormalizeProjectDescription(t *testing.T) {
	t.Parallel()
	text := "Cambiar el plan"
	tests := []struct {
		name    string
		in      string
		want    *string
		wantErr error
	}{
		{name: "recorta espacios", in: "  Cambiar el plan \n", want: &text},
		{name: "vacío es nil", in: ""},
		{name: "solo espacios es nil", in: " \t\n "},
		{name: "5000 puntos de código se aceptan", in: strings.Repeat("ñ", 5000), want: func() *string { s := strings.Repeat("ñ", 5000); return &s }()},
		{name: "5001 puntos de código se rechazan", in: strings.Repeat("ñ", 5001), wantErr: ErrInvalidProjectDescription},
		{name: "NUL", in: "Plan\x00", wantErr: ErrInvalidProjectDescription},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := NormalizeProjectDescription(tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if (got == nil) != (tt.want == nil) || (got != nil && *got != *tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestParseTargetDate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		in      string
		want    *time.Time
		wantErr error
	}{
		{name: "fecha válida", in: "2026-12-15", want: func() *time.Time { d := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC); return &d }()},
		{name: "vacía es inválida", in: "", wantErr: ErrInvalidTargetDate},
		{name: "día que no existe", in: "2026-02-30", wantErr: ErrInvalidTargetDate},
		{name: "con hora", in: "2026-12-15T10:30:00Z", wantErr: ErrInvalidTargetDate},
		{name: "otro formato", in: "15/12/2026", wantErr: ErrInvalidTargetDate},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseTargetDate(tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if (got == nil) != (tt.want == nil) || (got != nil && !got.Equal(*tt.want)) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

// ParseTargetDate solo valida: el día leído sale por Format, sin depender de time.Local (issue #23). Equal no lo detecta: compara instantes.
func TestParseTargetDateKeepsCalendarDay(t *testing.T) {
	t.Parallel()
	got, err := ParseTargetDate("2026-12-15")
	if err != nil {
		t.Fatalf("ParseTargetDate: %v", err)
	}
	if d := got.Format(time.DateOnly); d != "2026-12-15" {
		t.Fatalf("Format = %q, want 2026-12-15", d)
	}
	if _, err := ParseTargetDate("15/12/2026"); !errors.Is(err, ErrInvalidTargetDate) {
		t.Fatalf("err = %v, want ErrInvalidTargetDate", err)
	}
}

func TestValidatePostponementReason(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr error
	}{
		{name: "recorta espacios", in: "  Se movió la entrega  ", want: "Se movió la entrega"},
		{name: "vacío", in: "", wantErr: ErrInvalidPostponementReason},
		{name: "solo espacios", in: " \t\n ", wantErr: ErrInvalidPostponementReason},
		{name: "NUL al final", in: "Motivo\x00", wantErr: ErrInvalidPostponementReason},
		{name: "500 puntos de código se aceptan", in: strings.Repeat("ñ", 500), want: strings.Repeat("ñ", 500)},
		{name: "501 puntos de código se rechazan", in: strings.Repeat("ñ", 501), wantErr: ErrInvalidPostponementReason},
		{name: "los espacios de los extremos no cuentan", in: " " + strings.Repeat("a", 500) + " ", want: strings.Repeat("a", 500)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := ValidatePostponementReason(tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// Postergar exige fecha objetivo y una nueva estrictamente posterior (RN-47): la misma fecha o una anterior se rechaza.
func TestCheckPostponement(t *testing.T) {
	t.Parallel()
	current := time.Date(2026, 12, 15, 3, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		current *time.Time
		next    time.Time
		wantErr error
	}{
		{name: "sin fecha objetivo", current: nil, next: current.AddDate(0, 0, 1), wantErr: ErrNoTargetDate},
		{name: "un día después", current: &current, next: current.AddDate(0, 0, 1)},
		{name: "un segundo después", current: &current, next: current.Add(time.Second)},
		{name: "la misma fecha", current: &current, next: current, wantErr: ErrInvalidPostponementDate},
		{name: "una fecha anterior", current: &current, next: current.AddDate(0, 0, -1), wantErr: ErrInvalidPostponementDate},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := CheckPostponement(tt.current, tt.next); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestCustomContextCode(t *testing.T) {
	t.Parallel()
	if got := CustomContextCode("0190-abc"); got != "custom_0190-abc" {
		t.Fatalf("CustomContextCode = %q, want custom_0190-abc", got)
	}
}

func TestValidateBatchIDs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		ids     []string
		wantErr error
	}{
		{name: "vacío", wantErr: ErrInvalidBatch},
		{name: "una sola", ids: distinctIDs(1), wantErr: ErrInvalidBatch},
		{name: "dos", ids: distinctIDs(2)},
		{name: "diez", ids: distinctIDs(10)},
		{name: "once", ids: distinctIDs(11), wantErr: ErrInvalidBatch},
		{name: "repetida", ids: []string{"act-a", "act-b", "act-a"}, wantErr: ErrInvalidBatch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := ValidateBatchIDs(tt.ids); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestCheckBatch(t *testing.T) {
	t.Parallel()
	under10 := func(id string) ActionSnapshot { return ActionSnapshot{ID: id, ContextCode: "under_10_min"} }
	tests := []struct {
		name      string
		requested []string
		found     []ActionSnapshot
		wantErr   error
	}{
		{name: "todas elegibles", requested: []string{"a", "b"}, found: []ActionSnapshot{under10("a"), under10("b")}},
		{name: "falta una (404)", requested: []string{"a", "b"}, found: []ActionSnapshot{under10("a")}, wantErr: ErrNotFound},
		{name: "ninguna encontrada (404)", requested: []string{"a", "b"}, wantErr: ErrNotFound},
		{name: "hecha (422)", requested: []string{"a", "b"}, found: []ActionSnapshot{under10("a"), {ID: "b", Done: true, ContextCode: "under_10_min"}}, wantErr: ErrBatchNotEligible},
		{name: "de otro contexto (422)", requested: []string{"a", "b"}, found: []ActionSnapshot{under10("a"), {ID: "b", ContextCode: "computer"}}, wantErr: ErrBatchNotEligible},
		// 404 gana sobre 422: la que falta puede venir después de una no elegible.
		{name: "no elegible y falta otra: 404", requested: []string{"a", "b"}, found: []ActionSnapshot{{ID: "a", Done: true, ContextCode: "under_10_min"}}, wantErr: ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := CheckBatch(tt.requested, tt.found); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

// El orden pedido tiene que ser la Bolsa actual completa: el orden de los ids no importa para validar, sí que no sobre, falte ni se repita ninguno (RN-44).
func TestCheckFutureOrder(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		requested []string
		current   []string
		wantErr   error
	}{
		{name: "mismo conjunto en otro orden", requested: []string{"c", "a", "b"}, current: []string{"a", "b", "c"}},
		{name: "mismo orden", requested: []string{"a", "b"}, current: []string{"a", "b"}},
		{name: "Bolsa vacía", requested: nil, current: nil},
		{name: "falta uno", requested: []string{"a"}, current: []string{"a", "b"}, wantErr: ErrInvalidFutureOrder},
		{name: "sobra uno", requested: []string{"a", "b", "c"}, current: []string{"a", "b"}, wantErr: ErrInvalidFutureOrder},
		{name: "uno ajeno", requested: []string{"a", "x"}, current: []string{"a", "b"}, wantErr: ErrInvalidFutureOrder},
		{name: "repetido con el largo de la Bolsa", requested: []string{"a", "a"}, current: []string{"a", "b"}, wantErr: ErrInvalidFutureOrder},
		{name: "pedido vacío con Bolsa", requested: nil, current: []string{"a"}, wantErr: ErrInvalidFutureOrder},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := CheckFutureOrder(tt.requested, tt.current); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

// Una columna por contexto, en el orden dado; una acción cuyo contexto no está en la lista se descarta.
func TestGroupByContext(t *testing.T) {
	t.Parallel()
	rock := inbox.Context{ID: "ctx-rock", Code: "rock", Name: "Roca"}
	compu := inbox.Context{ID: "ctx-compu", Code: "computer", Name: "Compu"}
	actions := []inbox.NextAction{
		{ID: "a1", ContextID: "ctx-compu"},
		{ID: "a2", ContextID: "ctx-compu"},
		{ID: "a3", ContextID: "ctx-ajeno"},
	}
	groups := GroupByContext([]inbox.Context{rock, compu}, actions)
	if len(groups) != 2 || groups[0].Context != rock || groups[1].Context != compu {
		t.Fatalf("groups = %+v, want una columna por contexto en orden", groups)
	}
	if len(groups[0].Actions) != 0 {
		t.Fatalf("Roca = %+v, want sin acciones", groups[0].Actions)
	}
	if len(groups[1].Actions) != 2 || groups[1].Actions[0].ID != "a1" || groups[1].Actions[1].ID != "a2" {
		t.Fatalf("Compu = %+v, want a1 y a2 en ese orden", groups[1].Actions)
	}
}

func TestValidateProjectLink(t *testing.T) {
	none := []string{}
	for _, tc := range []struct {
		name         string
		areas, goals []string
		want         []error
	}{
		{"sin vínculo", none, none, nil},
		{"solo áreas", []string{"a", "b"}, none, nil},
		{"áreas y objetivos", []string{"a", "b"}, []string{"g", "h"}, nil},
		{"objetivo sin área", none, []string{"g"}, []error{ErrInvalidLinkGoal}},
		{"área malformada", []string{"a", ""}, none, []error{ErrInvalidLinkArea}},
		{"objetivo malformado", []string{"a"}, []string{""}, []error{ErrInvalidLinkGoal}},
		{"área repetida", []string{"a", "a"}, none, []error{ErrInvalidLinkArea}},
		{"objetivo repetido", []string{"a"}, []string{"g", "g"}, []error{ErrInvalidLinkGoal}},
		{"faltan las dos listas", nil, nil, []error{ErrInvalidLinkArea, ErrInvalidLinkGoal}},
		{"las dos malformadas", []string{""}, []string{""}, []error{ErrInvalidLinkArea, ErrInvalidLinkGoal}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateProjectLink(tc.areas, tc.goals)
			if len(tc.want) == 0 {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			for _, want := range tc.want {
				if !errors.Is(err, want) {
					t.Fatalf("falta %v en %v", want, err)
				}
			}
			if u, ok := err.(interface{ Unwrap() []error }); !ok || len(u.Unwrap()) != len(tc.want) {
				t.Fatalf("errores = %v, want %v", err, tc.want)
			}
		})
	}
}
