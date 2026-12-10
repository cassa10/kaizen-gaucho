package kanban

import (
	"strings"
	"testing"
	"time"
)

// Vencida solo si el seguimiento es anterior a hoy. Igual a hoy es none, sin badge.
func TestFollowUpDueStatus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		followUp string
		want     string
	}{
		{name: "ayer: vencida", followUp: "2026-12-09", want: DueOverdue},
		{name: "mes anterior: vencida", followUp: "2026-11-30", want: DueOverdue},
		{name: "igual a hoy: none, sin badge", followUp: "2026-12-10", want: DueNone},
		{name: "mañana: none", followUp: "2026-12-11", want: DueNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := FollowUpDueStatus("2026-12-10", tt.followUp); got != tt.want {
				t.Fatalf("FollowUpDueStatus(hoy, %q) = %q, want %q", tt.followUp, got, tt.want)
			}
		})
	}
}

// Vencidos primero; después el resto (próximos y seguimientos de hoy), por fecha clave y, si empatan, por id.
func TestSortWaiting(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC) // 09:00 del 10 en UTC-3
	when := func(hours int) time.Time { return now.Add(time.Duration(hours) * time.Hour) }
	delegada := func(id, followUp string) WaitingItem {
		return WaitingItem{ID: id, DateKey: followUp, DueStatus: FollowUpDueStatus("2026-12-10", followUp)}
	}
	recordatorio := func(id string, at time.Time, warnHours int) WaitingItem {
		return WaitingItem{ID: id, DateKey: LocalDate(at, ba), At: at, DueStatus: ReminderDueStatus(now, at, warnHours)}
	}
	tests := []struct {
		name string
		in   []WaitingItem
		want string
	}{
		{
			name: "vencidos primero, aunque el resto sea del mismo día y tenga mejor id",
			in:   []WaitingItem{delegada("a-hoy", "2026-12-10"), recordatorio("z-vencido", when(-3), 0)},
			want: "z-vencido,a-hoy",
		},
		{
			name: "dentro del grupo vencido, por fecha clave y después id",
			in: []WaitingItem{
				recordatorio("r-ayer", when(-27), 0),
				delegada("d-ayer", "2026-12-09"),
				delegada("d-antier", "2026-12-08"),
			},
			want: "d-antier,d-ayer,r-ayer",
		},
		{
			name: "en el resto, seguimiento de hoy y recordatorio próximo comparten grupo: fecha clave y después id",
			in: []WaitingItem{
				recordatorio("r-lejos", when(30), 48),
				recordatorio("r-hoy", when(5), 24),
				delegada("d-hoy", "2026-12-10"),
			},
			want: "d-hoy,r-hoy,r-lejos",
		},
		{
			name: "mismo día y grupo: por hora completa, no por id",
			in: []WaitingItem{
				recordatorio("a-tarde", when(5), 24),
				recordatorio("b-temprano", when(2), 24),
			},
			want: "b-temprano,a-tarde",
		},
		{
			name: "misma fecha: la delegada (sin hora) antes que el recordatorio, aunque su id vaya después",
			in: []WaitingItem{
				recordatorio("a-hoy", when(5), 24),
				delegada("z-hoy", "2026-12-10"),
			},
			want: "z-hoy,a-hoy",
		},
		{
			name: "misma hora completa: desempate por id",
			in: []WaitingItem{
				recordatorio("y-misma-hora", when(5), 24),
				recordatorio("x-misma-hora", when(5), 24),
			},
			want: "x-misma-hora,y-misma-hora",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			SortWaiting(tt.in)
			var got []string
			for _, w := range tt.in {
				got = append(got, w.ID)
			}
			if strings.Join(got, ",") != tt.want {
				t.Fatalf("orden = %v, want %s", got, tt.want)
			}
		})
	}
}

// Los tipos de En Espera son los valores de kind en la API (WaitingItem en openapi.yaml).
func TestWaitingKinds(t *testing.T) {
	t.Parallel()
	if WaitingDelegated != "delegated" || WaitingReminder != "reminder" {
		t.Fatalf("tipos = %q, %q; want delegated, reminder", WaitingDelegated, WaitingReminder)
	}
}
