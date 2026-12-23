package habit

import (
	"errors"
	"strings"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
)

func TestHabitValidation(t *testing.T) {
	for _, tt := range []struct {
		name      string
		frequency Frequency
		days      int
		want      []error
	}{
		{" Caminar ", Weekly, 1, nil},
		{"Caminar", Weekly, 7, nil},
		{"Caminar", Weekly, 8, []error{ErrGoalDays}},
		{"Leer", Monthly, 31, nil},
		{"Leer", Monthly, 32, []error{ErrGoalDays}},
		{strings.Repeat("á", 200), Monthly, 1, nil},
		{strings.Repeat("á", 201), Monthly, 1, []error{inbox.ErrInvalidTitle}},
		{"Leer\x00", Monthly, 1, []error{inbox.ErrInvalidTitle}},
		{"  ", "daily", 0, []error{inbox.ErrInvalidTitle, ErrFrequency, ErrGoalDays}},
	} {
		got, err := (Habit{Name: tt.name, Frequency: tt.frequency, GoalDays: tt.days}).Validate()
		if len(tt.want) == 0 {
			want := Habit{Name: strings.TrimSpace(tt.name), Frequency: tt.frequency, GoalDays: tt.days}
			if err != nil || got != want {
				t.Fatalf("Validate(%q, %s, %d) = %+v, %v; se esperaba %+v", tt.name, tt.frequency, tt.days, got, err, want)
			}
			continue
		}
		for _, want := range tt.want {
			if !errors.Is(err, want) {
				t.Errorf("Validate(%q, %s, %d) = %v; falta %v", tt.name, tt.frequency, tt.days, err, want)
			}
		}
	}
}

func TestHabitWeightValidation(t *testing.T) {
	intPtr := func(n int) *int { return &n }
	for _, tt := range []struct {
		name   string
		weight *int
		want   error
	}{
		{"sin peso", nil, nil},
		{"peso mínimo", intPtr(1), nil},
		{"peso máximo", intPtr(100), nil},
		{"cero", intPtr(0), ErrWeight},
		{"negativo", intPtr(-1), ErrWeight},
		{"sobre el máximo", intPtr(101), ErrWeight},
	} {
		_, err := (Habit{Name: "Caminar", Frequency: Weekly, GoalDays: 1, Weight: tt.weight}).Validate()
		if !errors.Is(err, tt.want) {
			t.Errorf("%s: Validate() = %v; se esperaba %v", tt.name, err, tt.want)
		}
	}
}
func TestHabitEmojiValidation(t *testing.T) {
	strPtr := func(s string) *string { return &s }
	for _, tt := range []struct {
		name  string
		emoji *string
		want  error
	}{
		{"sin emoji", nil, nil},
		{"vacío es sin emoji", strPtr(""), nil},
		{"persona", strPtr("🏃"), nil},
		{"persona con tono y selector", strPtr("🏃🏽\u200D♀\uFE0F"), nil},
		{"familia", strPtr("👨\u200D👩\u200D👧"), nil},
		{"bandera", strPtr("🇦🇷"), nil},
		{"keycap", strPtr("1\uFE0F\u20E3"), nil},
		{"corazón", strPtr("❤\uFE0F"), nil},
		{"corazón sin selector", strPtr("❤"), nil},
		{"estrella", strPtr("⭐"), nil},
		{"bandera de etiqueta", strPtr("🏴\U000E0067\U000E0062\U000E0065\U000E006E\U000E0067\U000E007F"), nil},
		{"espacios de los extremos", strPtr(" 📚 "), nil},
		{"texto", strPtr("a"), ErrEmoji},
		{"número sin keycap", strPtr("1"), ErrEmoji},
		{"símbolo que no es emoji", strPtr("✓"), ErrEmoji},
		{"dos emojis", strPtr("🏃🏃"), ErrEmoji},
		{"emoji y texto", strPtr("🏃a"), ErrEmoji},
		{"solo espacio", strPtr(" "), ErrEmoji},
		{"modificador suelto", strPtr("🏽"), ErrEmoji},
		{"selector suelto", strPtr("\uFE0F"), ErrEmoji},
		{"unión suelta", strPtr("\u200D"), ErrEmoji},
		{"bytes inválidos", strPtr("\xff"), ErrEmoji},
	} {
		_, err := (Habit{Name: "Caminar", Frequency: Weekly, GoalDays: 1, Emoji: tt.emoji}).Validate()
		if !errors.Is(err, tt.want) {
			t.Errorf("%s: Validate() = %v; se esperaba %v", tt.name, err, tt.want)
		}
	}
}

// El emoji se guarda en la forma completa del catálogo, sin espacios de los extremos.
func TestHabitEmojiStoresCanonicalForm(t *testing.T) {
	for in, want := range map[string]string{"❤": "❤\uFE0F", " 📚 ": "📚", "🏃": "🏃"} {
		emoji := in
		got, err := (Habit{Name: "Caminar", Frequency: Weekly, GoalDays: 1, Emoji: &emoji}).Validate()
		if err != nil || got.Emoji == nil || *got.Emoji != want {
			t.Fatalf("Validate(%q) = %+v, %v; se esperaba %q", in, got.Emoji, err, want)
		}
	}
}

func TestHabitEmptyEmojiBecomesNil(t *testing.T) {
	empty := ""
	got, err := (Habit{Name: "Caminar", Frequency: Weekly, GoalDays: 1, Emoji: &empty}).Validate()
	if err != nil || got.Emoji != nil {
		t.Fatalf("Validate() = %+v, %v; se esperaba sin emoji", got, err)
	}
}

func TestHabitReminderTimeValidation(t *testing.T) {
	strPtr := func(s string) *string { return &s }
	for _, tt := range []struct {
		name string
		at   *string
		want error
	}{
		{"sin hora", nil, nil},
		{"vacía es sin hora", strPtr(""), nil},
		{"medianoche", strPtr("00:00"), nil},
		{"último minuto", strPtr("23:59"), nil},
		{"24:00", strPtr("24:00"), ErrReminderTime},
		{"minutos 60", strPtr("09:60"), ErrReminderTime},
		{"hora sin cero", strPtr("9:05"), ErrReminderTime},
		{"con segundos", strPtr("09:05:00"), ErrReminderTime},
		{"solo espacio", strPtr(" "), ErrReminderTime},
	} {
		got, err := (Habit{Name: "Caminar", Frequency: Weekly, GoalDays: 1, ReminderTime: tt.at}).Validate()
		if !errors.Is(err, tt.want) {
			t.Errorf("%s: Validate() = %v; se esperaba %v", tt.name, err, tt.want)
		}
		if tt.at != nil && *tt.at == "" && got.ReminderTime != nil {
			t.Errorf("%s: se esperaba sin hora", tt.name)
		}
	}
}
