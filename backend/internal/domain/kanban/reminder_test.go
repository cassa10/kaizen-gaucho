package kanban

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// Vencido si ya pasó; próximo desde reminder_at menos las horas de aviso, inclusive; si no, none (RN-36).
func TestReminderDueStatus(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name       string
		reminderAt time.Time
		warnHours  int
		want       string
	}{
		{name: "un segundo antes de ahora: vencido", reminderAt: now.Add(-time.Second), warnHours: 24, want: DueOverdue},
		{name: "justo ahora: próximo, no vencido", reminderAt: now, warnHours: 24, want: DueUpcoming},
		{name: "justo ahora sin aviso: próximo", reminderAt: now, warnHours: 0, want: DueUpcoming},
		{name: "dentro del aviso: próximo", reminderAt: now.Add(5 * time.Hour), warnHours: 24, want: DueUpcoming},
		{name: "en el borde del aviso: próximo", reminderAt: now.Add(24 * time.Hour), warnHours: 24, want: DueUpcoming},
		{name: "un segundo antes del aviso: none", reminderAt: now.Add(24*time.Hour + time.Second), warnHours: 24, want: DueNone},
		{name: "sin aviso y en el futuro: none", reminderAt: now.Add(time.Minute), warnHours: 0, want: DueNone},
		{name: "otro offset, mismo instante: próximo", reminderAt: now.In(time.FixedZone("UTC-3", -3*60*60)), warnHours: 0, want: DueUpcoming},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := ReminderDueStatus(now, tt.reminderAt, tt.warnHours); got != tt.want {
				t.Fatalf("ReminderDueStatus(%v, %d) = %q, want %q", tt.reminderAt, tt.warnHours, got, tt.want)
			}
		})
	}
}

// Las horas de aviso van de 0 a 720, inclusive.
func TestValidateWarnBeforeHours(t *testing.T) {
	t.Parallel()
	tests := []struct {
		hours   int
		wantErr error
	}{
		{hours: -1, wantErr: ErrInvalidWarnBeforeHours},
		{hours: 0},
		{hours: 24},
		{hours: 720},
		{hours: 721, wantErr: ErrInvalidWarnBeforeHours},
	}
	for _, tt := range tests {
		if err := ValidateWarnBeforeHours(tt.hours); !errors.Is(err, tt.wantErr) {
			t.Fatalf("ValidateWarnBeforeHours(%d) = %v, want %v", tt.hours, err, tt.wantErr)
		}
	}
}

// Primero los vencidos, después los próximos y al final el resto; dentro de cada grupo por reminder_at y, si empatan, por id (RN-36).
func TestSortReminders(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	rs := []ReminderView{
		{ID: "none-temprano", ReminderAt: at.Add(2 * time.Hour), DueStatus: DueNone},
		{ID: "upcoming-tarde", ReminderAt: at.Add(10 * time.Hour), DueStatus: DueUpcoming},
		{ID: "overdue-b", ReminderAt: at.Add(-time.Hour), DueStatus: DueOverdue},
		{ID: "none-tarde", ReminderAt: at.Add(48 * time.Hour), DueStatus: DueNone},
		{ID: "overdue-a", ReminderAt: at.Add(-time.Hour), DueStatus: DueOverdue},
		{ID: "upcoming-temprano", ReminderAt: at.Add(3 * time.Hour), DueStatus: DueUpcoming},
		{ID: "overdue-viejo", ReminderAt: at.Add(-48 * time.Hour), DueStatus: DueOverdue},
	}
	SortReminders(rs)
	var got []string
	for _, r := range rs {
		got = append(got, r.ID)
	}
	want := "overdue-viejo,overdue-a,overdue-b,upcoming-temprano,upcoming-tarde,none-temprano,none-tarde"
	if strings.Join(got, ",") != want {
		t.Fatalf("orden = %v, want %s", got, want)
	}
}
