package identidad

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeDisplayName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr error
	}{
		{name: "recorta espacios", in: "  Ana  ", want: "Ana"},
		{name: "vacío", in: "", wantErr: ErrInvalidDisplayName},
		{name: "solo espacios", in: " \t ", wantErr: ErrInvalidDisplayName},
		{name: "100 puntos de código se aceptan", in: strings.Repeat("ñ", 100), want: strings.Repeat("ñ", 100)},
		{name: "101 puntos de código se rechazan", in: strings.Repeat("ñ", 101), wantErr: ErrDisplayNameTooLong},
		// El largo se mide después de recortar los espacios de los extremos.
		{name: "los espacios no cuentan para el largo", in: " " + strings.Repeat("a", 100) + " ", want: strings.Repeat("a", 100)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := NormalizeDisplayName(tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}
