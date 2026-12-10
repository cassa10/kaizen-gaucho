package inbox

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// TestNewDelegation cubre RN-37: la delegación solo vive en el contexto Delegar, y un recordatorio no se delega.
func TestNewDelegation(t *testing.T) {
	t.Parallel()
	ptr := func(s string) *string { return &s }
	day := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }
	tests := []struct {
		name     string
		context  string
		reminder bool
		to       *string
		followUp *string
		want     *Delegation // nil: no hay delegación que guardar
		wantErr  error
	}{
		// Los campos solo se aceptan en Delegar.
		{name: "otro contexto con persona", context: "computer", to: ptr("Juan"), wantErr: ErrDelegationNotAllowed},
		{name: "otro contexto con fecha", context: "computer", followUp: ptr("2026-12-20"), wantErr: ErrDelegationNotAllowed},
		{name: "otro contexto con ambos campos", context: "computer", to: ptr("Juan"), followUp: ptr("2026-12-20"), wantErr: ErrDelegationNotAllowed},
		{name: "otro contexto sin campos", context: "computer"},
		// Delegar exige la persona y la fecha de seguimiento.
		{name: "Delegar sin campos", context: DelegateContextCode, wantErr: ErrDelegatedToRequired},
		{name: "Delegar sin fecha", context: DelegateContextCode, to: ptr("Juan"), wantErr: ErrFollowUpDateRequired},
		{name: "Delegar sin persona", context: DelegateContextCode, followUp: ptr("2026-12-20"), wantErr: ErrDelegatedToRequired},
		{name: "persona vacía tras recortar", context: DelegateContextCode, to: ptr("   "), followUp: ptr("2026-12-20"), wantErr: ErrInvalidDelegatedTo},
		{name: "persona con NUL", context: DelegateContextCode, to: ptr("Ju\x00an"), followUp: ptr("2026-12-20"), wantErr: ErrInvalidDelegatedTo},
		{name: "persona de 201 caracteres", context: DelegateContextCode, to: ptr(strings.Repeat("ñ", 201)), followUp: ptr("2026-12-20"), wantErr: ErrInvalidDelegatedTo},
		{name: "los espacios cuentan para el largo", context: DelegateContextCode, to: ptr(" " + strings.Repeat("a", 200) + " "), followUp: ptr("2026-12-20"), wantErr: ErrInvalidDelegatedTo},
		{name: "persona de 200 caracteres se acepta", context: DelegateContextCode, to: ptr(strings.Repeat("ñ", 200)), followUp: ptr("2026-12-20"), want: &Delegation{To: strings.Repeat("ñ", 200), FollowUp: day(2026, 12, 20)}},
		{name: "fecha con otro formato", context: DelegateContextCode, to: ptr("Juan"), followUp: ptr("20/12/2026"), wantErr: ErrInvalidFollowUpDate},
		{name: "fecha vacía", context: DelegateContextCode, to: ptr("Juan"), followUp: ptr(""), wantErr: ErrInvalidFollowUpDate},
		{name: "fecha inexistente", context: DelegateContextCode, to: ptr("Juan"), followUp: ptr("2026-02-30"), wantErr: ErrInvalidFollowUpDate},
		{name: "fecha pasada se acepta", context: DelegateContextCode, to: ptr("Juan"), followUp: ptr("2020-01-01"), want: &Delegation{To: "Juan", FollowUp: day(2020, 1, 1)}},
		{name: "caso feliz recorta la persona", context: DelegateContextCode, to: ptr("  Juan Pérez  "), followUp: ptr("2026-12-20"), want: &Delegation{To: "Juan Pérez", FollowUp: day(2026, 12, 20)}},
		// Recordatorios: no se delegan.
		{name: "recordatorio en Delegar sin campos", context: DelegateContextCode, reminder: true, wantErr: ErrReminderNotDelegable},
		{name: "recordatorio en Delegar con campos", context: DelegateContextCode, reminder: true, to: ptr("Juan"), followUp: ptr("2026-12-20"), wantErr: ErrReminderNotDelegable},
		{name: "recordatorio en otro contexto sin campos", context: "computer", reminder: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := NewDelegation(tt.context, tt.reminder, tt.to, tt.followUp)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if (got == nil) != (tt.want == nil) {
				t.Fatalf("got %+v, want %+v", got, tt.want)
			}
			if got != nil && (got.To != tt.want.To || !got.FollowUp.Equal(tt.want.FollowUp)) {
				t.Fatalf("got %+v, want %+v", *got, *tt.want)
			}
		})
	}
}
