package kanban

import (
	"testing"
	"time"
)

// ba es UTC-3 fijo para el test: la zona real llega como IANA y la carga app.
var ba = time.FixedZone("UTC-3", -3*60*60)

// La fecha de hoy depende de la zona del usuario: a las 02:00 UTC del 9 todavía es el 8 en UTC-3.
func TestLocalDateUsesTheGivenZone(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)
	if got := LocalDate(now, ba); got != "2026-12-08" {
		t.Fatalf("LocalDate en UTC-3 = %q, want 2026-12-08", got)
	}
	if got := LocalDate(now, time.UTC); got != "2026-12-09" {
		t.Fatalf("LocalDate en UTC = %q, want 2026-12-09", got)
	}
}

// Solo una fecha anterior a hoy está vencida. Sin fecha o con fecha de hoy o futura, none.
func TestDueStatus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		actionDate *string
		want       string
	}{
		{name: "sin fecha", actionDate: nil, want: DueNone},
		{name: "fecha de ayer: vencida", actionDate: datePtr("2026-12-07"), want: DueOverdue},
		{name: "fecha de hoy: no vencida", actionDate: datePtr("2026-12-08"), want: DueNone},
		{name: "fecha de mañana: no vencida", actionDate: datePtr("2026-12-09"), want: DueNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := DueStatus(tt.actionDate, "2026-12-08"); got != tt.want {
				t.Fatalf("DueStatus(%v) = %q, want %q", tt.actionDate, got, tt.want)
			}
		})
	}
}

func datePtr(s string) *string { return &s }
