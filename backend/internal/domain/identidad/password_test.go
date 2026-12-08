package identidad

import (
	"errors"
	"strings"
	"testing"
)

func TestValidatePassword(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		in      string
		wantErr bool
	}{
		{name: "11 caracteres se rechazan", in: strings.Repeat("a", 11), wantErr: true},
		{name: "12 caracteres se aceptan", in: strings.Repeat("a", 12)},
		{name: "128 caracteres se aceptan", in: strings.Repeat("a", 128)},
		{name: "129 caracteres se rechazan", in: strings.Repeat("a", 129), wantErr: true},
		// Puntos de código, no bytes: "ñ" ocupa 2 bytes y cuenta como 1.
		{name: "12 puntos de código con bytes multibyte", in: strings.Repeat("ñ", 12)},
		{name: "11 puntos de código con bytes multibyte", in: strings.Repeat("ñ", 11), wantErr: true},
		{name: "sin reglas de composición", in: "abcdefghijkl"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := ValidatePassword(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidatePassword() err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr && !errors.Is(err, ErrPasswordPolicy) {
				t.Fatalf("err = %v, want ErrPasswordPolicy", err)
			}
		})
	}
}
