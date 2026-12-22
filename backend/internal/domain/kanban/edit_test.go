package kanban

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeActionDescription(t *testing.T) {
	t.Parallel()
	text := "Llamar antes de las 10"
	tests := []struct {
		name    string
		in      string
		want    *string
		wantErr error
	}{
		{name: "recorta espacios", in: "  Llamar antes de las 10 \n", want: &text},
		{name: "vacía es nil (NULL), nunca cadena vacía", in: ""},
		{name: "solo espacios es nil", in: " \t\n "},
		{name: "5000 puntos de código se aceptan", in: strings.Repeat("ñ", 5000), want: func() *string { s := strings.Repeat("ñ", 5000); return &s }()},
		{name: "5001 puntos de código se rechazan", in: strings.Repeat("ñ", 5001), wantErr: ErrInvalidActionDescription},
		{name: "NUL", in: "Llamar\x00", wantErr: ErrInvalidActionDescription},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := NormalizeActionDescription(tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if (got == nil) != (tt.want == nil) || (got != nil && *got != *tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestValidateDay(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		in      string
		wantErr error
	}{
		{name: "fecha válida", in: "2026-12-15"},
		{name: "día que no existe", in: "2026-02-30", wantErr: ErrInvalidActionDate},
		{name: "vacía es inválida", in: "", wantErr: ErrInvalidActionDate},
		{name: "con hora", in: "2026-12-15T10:30:00Z", wantErr: ErrInvalidActionDate},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := ValidateDay(tt.in); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}
