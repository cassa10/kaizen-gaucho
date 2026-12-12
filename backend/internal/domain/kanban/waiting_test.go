package kanban

import (
	"strings"
	"testing"
	"time"
)

// Vencidos primero; después el resto (próximos y seguimientos de hoy), por fecha clave y, si empatan, por id.
func TestSortWaiting(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC) // 09:00 del 10 en UTC-3
	when := func(hours int) time.Time { return now.Add(time.Duration(hours) * time.Hour) }
	startOf := func(day string) time.Time {
		start, err := StartOfDay(day, ba)
		if err != nil {
			t.Fatal(err)
		}
		return start
	}
	delegada := func(id, followUp string) WaitingItem {
		fu := startOf(followUp)
		return WaitingItem{ID: id, DateKey: fu, DueStatus: DueStatus(&fu, "2026-12-10", ba)}
	}
	recordatorio := func(id string, at time.Time, warnHours int) WaitingItem {
		return WaitingItem{ID: id, DateKey: startOf(LocalDate(at, ba)), At: at, DueStatus: ReminderDueStatus(now, at, warnHours)}
	}
	// programada es una week o una stale: lleva la fecha de la acción como clave y, como la delegada, At en cero.
	programada := func(id, kind, day string) WaitingItem {
		key := startOf(day)
		return WaitingItem{ID: id, Kind: kind, DateKey: key, ActionDate: &key, DueStatus: DueStatus(&key, "2026-12-10", ba)}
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
		{
			name: "week y stale empatan con la delegada en la misma fecha (At en cero): por id, no por tipo",
			in: []WaitingItem{
				delegada("m-delegada", "2026-12-07"),
				programada("z-week", WaitingWeek, "2026-12-07"),
				programada("a-stale", WaitingStale, "2026-12-07"),
			},
			want: "a-stale,m-delegada,z-week",
		},
		{
			name: "la week (At en cero) va antes que el recordatorio de la misma fecha, aunque su id vaya después",
			in: []WaitingItem{
				recordatorio("a-ayer", when(-27), 0),
				programada("z-week", WaitingWeek, "2026-12-09"),
			},
			want: "z-week,a-ayer",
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
	if WaitingDelegated != "delegated" || WaitingReminder != "reminder" || WaitingWeek != "week" || WaitingStale != "stale" {
		t.Fatalf("tipos = %q, %q, %q, %q; want delegated, reminder, week, stale", WaitingDelegated, WaitingReminder, WaitingWeek, WaitingStale)
	}
}
