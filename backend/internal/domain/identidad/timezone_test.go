package identidad

import (
	"errors"
	"testing"
)

func TestNormalizeTimezone(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		in      string
		wantErr error
	}{
		{name: "zona IANA", in: "America/Argentina/Buenos_Aires"},
		{name: "UTC es IANA", in: "UTC"},
		{name: "vacía", in: "", wantErr: ErrInvalidTimezone},
		{name: "Local no es IANA", in: "Local", wantErr: ErrInvalidTimezone},
		{name: "zona inexistente", in: "Mars/Olympus", wantErr: ErrInvalidTimezone},
		{name: "espacios de más", in: " UTC", wantErr: ErrInvalidTimezone},
		{name: "ruta fuera de zoneinfo", in: "../../etc/passwd", wantErr: ErrInvalidTimezone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := NormalizeTimezone(tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if err == nil && got != tt.in {
				t.Fatalf("got %q, want %q", got, tt.in)
			}
		})
	}
}
