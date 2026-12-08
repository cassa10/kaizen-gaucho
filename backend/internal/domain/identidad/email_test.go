package identidad

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeEmail(t *testing.T) {
	t.Parallel()
	email254 := strings.Repeat("a", 64) + "@" + strings.Repeat("b", 184) + ".test"
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{name: "normaliza mayúsculas y espacios", in: "  Dueño@Kaizen.Test ", want: "dueño@kaizen.test"},
		{name: "vacío", in: "   ", wantErr: true},
		{name: "sin arroba", in: "dueno.kaizen.test", wantErr: true},
		{name: "dos arrobas", in: "a@b@c.test", wantErr: true},
		{name: "parte local vacía", in: "@kaizen.test", wantErr: true},
		{name: "dominio vacío", in: "dueno@", wantErr: true},
		{name: "254 caracteres se aceptan", in: email254, want: email254},
		{name: "255 caracteres se rechazan", in: strings.Repeat("a", 64) + "@" + strings.Repeat("b", 185) + ".test", wantErr: true},
		{name: "tabulador en medio", in: "due\tno@kaizen.test", wantErr: true},
		{name: "NUL en medio", in: "dueno\x00@kaizen.test", wantErr: true},
		{name: "salto de línea al final", in: "dueno@kaizen.test\n", wantErr: true},
		{name: "DEL (U+007F)", in: "dueno\x7f@kaizen.test", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := NormalizeEmail(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("NormalizeEmail(%q) err = %v, wantErr %v", tt.in, err, tt.wantErr)
			}
			if tt.wantErr && !errors.Is(err, ErrInvalidEmail) {
				t.Fatalf("err = %v, want ErrInvalidEmail", err)
			}
			if !tt.wantErr && got != tt.want {
				t.Fatalf("NormalizeEmail(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
