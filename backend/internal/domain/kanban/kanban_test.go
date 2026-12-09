package kanban

import (
	"errors"
	"strings"
	"testing"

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
