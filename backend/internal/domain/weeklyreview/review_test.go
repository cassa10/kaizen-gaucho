package weeklyreview

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func weekdayPtr(d time.Weekday) *time.Weekday { return &d }

func TestValidate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		goals []Goal
		want  error
	}{
		{name: "sin metas", goals: nil},
		{name: "tres metas", goals: []Goal{{Title: "a"}, {Title: "b", Progress: 50}, {Title: "c", Progress: 100}}},
		{name: "avance en los bordes", goals: []Goal{{Title: "a", Progress: 0}, {Title: "b", Progress: 100}}},
		{name: "título de 200 caracteres", goals: []Goal{{Title: strings.Repeat("a", 200)}}},
		{name: "título con espacios en los extremos", goals: []Goal{{Title: "  meta  "}}},
		{name: "cuatro metas", goals: []Goal{{Title: "a"}, {Title: "b"}, {Title: "c"}, {Title: "d"}}, want: ErrTooManyGoals},
		{name: "título vacío", goals: []Goal{{Title: ""}}, want: ErrInvalidGoalTitle},
		{name: "título solo espacios", goals: []Goal{{Title: "   "}}, want: ErrInvalidGoalTitle},
		{name: "título de 201 caracteres", goals: []Goal{{Title: strings.Repeat("a", 201)}}, want: ErrInvalidGoalTitle},
		{name: "título con NUL", goals: []Goal{{Title: "a\x00b"}}, want: ErrInvalidGoalTitle},
		{name: "segunda meta inválida", goals: []Goal{{Title: "a"}, {Title: " "}}, want: ErrInvalidGoalTitle},
		{name: "avance negativo", goals: []Goal{{Title: "a", Progress: -1}}, want: ErrInvalidProgress},
		{name: "avance mayor a 100", goals: []Goal{{Title: "a", Progress: 101}}, want: ErrInvalidProgress},
		{name: "ids de meta distintos y vacíos repetidos", goals: []Goal{{ID: "g1", Title: "a"}, {Title: "b"}, {Title: "c"}}},
		{name: "id de meta repetido", goals: []Goal{{ID: "g1", Title: "a"}, {ID: "g1", Title: "b"}}, want: ErrInvalidGoalID},
		{name: "vínculos completos, la misma acción en dos metas", goals: []Goal{
			{Title: "a", Actions: []GoalAction{{ID: "x"}, {ID: "y"}}, AreaIDs: []string{"a1", "a2"}, GoalIDs: []string{"o1", "o2"}},
			{Title: "b", Actions: []GoalAction{{ID: "x"}}, AreaIDs: []string{"a1"}},
		}},
		{name: "acción repetida en una meta", goals: []Goal{{Title: "a", Actions: []GoalAction{{ID: "x"}, {ID: "x"}}}}, want: ErrInvalidGoalActions},
		{name: "acción con id vacío", goals: []Goal{{Title: "a", Actions: []GoalAction{{ID: ""}}}}, want: ErrInvalidGoalActions},
		{name: "área repetida", goals: []Goal{{Title: "a", AreaIDs: []string{"a1", "a1"}}}, want: ErrInvalidGoalAreas},
		{name: "área con id vacío", goals: []Goal{{Title: "a", AreaIDs: []string{""}}}, want: ErrInvalidGoalAreas},
		{name: "objetivo repetido", goals: []Goal{{Title: "a", AreaIDs: []string{"a1"}, GoalIDs: []string{"o1", "o1"}}}, want: ErrInvalidGoalObjectives},
		{name: "objetivo con id vacío", goals: []Goal{{Title: "a", AreaIDs: []string{"a1"}, GoalIDs: []string{""}}}, want: ErrInvalidGoalObjectives},
		{name: "objetivo sin áreas", goals: []Goal{{Title: "a", GoalIDs: []string{"o1"}}}, want: ErrInvalidGoalObjectives},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := Validate(tt.goals); !errors.Is(got, tt.want) {
				t.Fatalf("Validate() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestActionsDone(t *testing.T) {
	t.Parallel()
	g := Goal{Actions: []GoalAction{{ID: "a", Done: true}, {ID: "b"}, {ID: "c", Done: true}}}
	if got := g.ActionsDone(); got != 2 {
		t.Fatalf("ActionsDone() = %d, want 2", got)
	}
	if got := (Goal{}).ActionsDone(); got != 0 {
		t.Fatalf("ActionsDone() sin acciones = %d, want 0", got)
	}
}

// 2026-12-13 es domingo; la semana de ese domingo va del lunes 2026-12-07 al domingo 2026-12-13.
func TestWeekStart(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		day     string
		weekday *time.Weekday
		want    string
	}{
		{name: "sin día: lunes, desde un lunes", day: "2026-12-07", want: "2026-12-07"},
		{name: "sin día: lunes, desde un miércoles", day: "2026-12-09", want: "2026-12-07"},
		{name: "sin día: lunes, desde un domingo", day: "2026-12-13", want: "2026-12-07"},
		{name: "el día es hoy (medianoche)", day: "2026-12-09", weekday: weekdayPtr(time.Wednesday), want: "2026-12-09"},
		{name: "el día fue ayer", day: "2026-12-10", weekday: weekdayPtr(time.Wednesday), want: "2026-12-09"},
		{name: "el día es mañana: va a la semana anterior", day: "2026-12-08", weekday: weekdayPtr(time.Wednesday), want: "2026-12-02"},
		{name: "el día fue hace 6 días", day: "2026-12-15", weekday: weekdayPtr(time.Wednesday), want: "2026-12-09"},
		{name: "domingo desde domingo", day: "2026-12-13", weekday: weekdayPtr(time.Sunday), want: "2026-12-13"},
		{name: "domingo desde sábado", day: "2026-12-12", weekday: weekdayPtr(time.Sunday), want: "2026-12-06"},
		{name: "sábado desde domingo", day: "2026-12-13", weekday: weekdayPtr(time.Saturday), want: "2026-12-12"},
		{name: "cruza el fin de año", day: "2027-01-01", weekday: weekdayPtr(time.Monday), want: "2026-12-28"},
		{name: "cruza el fin de febrero bisiesto", day: "2028-03-01", weekday: weekdayPtr(time.Friday), want: "2028-02-25"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := WeekStart(tt.day, tt.weekday); got != tt.want {
				t.Fatalf("WeekStart(%q) = %q, want %q", tt.day, got, tt.want)
			}
		})
	}
}

func TestEditableWeek(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		weekStart string
		want      bool
	}{
		{name: "la actual", weekStart: "2026-12-09", want: true},
		{name: "la próxima", weekStart: "2026-12-16", want: true},
		{name: "la anterior", weekStart: "2026-12-02"},
		{name: "dos semanas adelante", weekStart: "2026-12-23"},
		{name: "un día después de la actual", weekStart: "2026-12-10"},
		{name: "un día antes de la próxima", weekStart: "2026-12-15"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := EditableWeek(tt.weekStart, "2026-12-09"); got != tt.want {
				t.Fatalf("EditableWeek(%q) = %v, want %v", tt.weekStart, got, tt.want)
			}
		})
	}
}

// La próxima semana cruza el fin de año: 2026-12-28 + 7 días es 2027-01-04.
func TestEditableWeekAcrossYear(t *testing.T) {
	t.Parallel()
	if !EditableWeek("2027-01-04", "2026-12-28") {
		t.Fatal("la semana del 2027-01-04 debería ser editable")
	}
}
