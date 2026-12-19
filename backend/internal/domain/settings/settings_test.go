package settings

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestWeeklyReviewValidate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		weekday int
		at      string
		wantErr error
	}{
		{name: "domingo a medianoche", weekday: 0, at: "00:00"},
		{name: "sábado 23:59", weekday: 6, at: "23:59"},
		{name: "día negativo", weekday: -1, at: "09:00", wantErr: ErrInvalidWeekday},
		{name: "día 7", weekday: 7, at: "09:00", wantErr: ErrInvalidWeekday},
		{name: "hora 24:00", weekday: 1, at: "24:00", wantErr: ErrInvalidReviewTime},
		{name: "minutos 60", weekday: 1, at: "09:60", wantErr: ErrInvalidReviewTime},
		{name: "hora sin cero", weekday: 1, at: "9:05", wantErr: ErrInvalidReviewTime},
		{name: "minutos de un dígito", weekday: 1, at: "09:5", wantErr: ErrInvalidReviewTime},
		{name: "sin dos puntos", weekday: 1, at: "0905", wantErr: ErrInvalidReviewTime},
		{name: "con segundos", weekday: 1, at: "09:05:00", wantErr: ErrInvalidReviewTime},
		{name: "con espacio", weekday: 1, at: "09:0 ", wantErr: ErrInvalidReviewTime},
		{name: "vacía", weekday: 1, at: "", wantErr: ErrInvalidReviewTime},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := WeeklyReview{Weekday: time.Weekday(tt.weekday), Time: tt.at}.Validate()
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func intPtr(n int) *int { return &n }

func weekdayPtr(d time.Weekday) *time.Weekday { return &d }

// Cada tipo de la Revisión mensual lleva exactamente sus campos: el día del mes de 1 a 28 (existe en todos los meses), el día de la semana de 0 a 6 y la hora HH:MM.
func TestMonthlyReviewValidate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		in      MonthlyReview
		wantErr error
	}{
		{name: "día 1", in: MonthlyReview{Kind: MonthlyKindDay, Day: intPtr(1), Time: "09:00"}},
		{name: "día 28", in: MonthlyReview{Kind: MonthlyKindDay, Day: intPtr(28), Time: "23:59"}},
		{name: "último domingo", in: MonthlyReview{Kind: MonthlyKindLastWeekday, Weekday: weekdayPtr(time.Sunday), Time: "00:00"}},
		{name: "último sábado", in: MonthlyReview{Kind: MonthlyKindLastWeekday, Weekday: weekdayPtr(time.Saturday), Time: "10:00"}},
		{name: "último día del mes", in: MonthlyReview{Kind: MonthlyKindLastDay, Time: "18:30"}},

		{name: "tipo vacío", in: MonthlyReview{Time: "09:00"}, wantErr: ErrInvalidMonthlyKind},
		{name: "tipo desconocido", in: MonthlyReview{Kind: "first_weekday", Weekday: weekdayPtr(time.Monday), Time: "09:00"}, wantErr: ErrInvalidMonthlyKind},
		{name: "tipo con mayúsculas", in: MonthlyReview{Kind: "DAY", Day: intPtr(5), Time: "09:00"}, wantErr: ErrInvalidMonthlyKind},

		{name: "día 0", in: MonthlyReview{Kind: MonthlyKindDay, Day: intPtr(0), Time: "09:00"}, wantErr: ErrInvalidMonthlyDay},
		{name: "día 29", in: MonthlyReview{Kind: MonthlyKindDay, Day: intPtr(29), Time: "09:00"}, wantErr: ErrInvalidMonthlyDay},
		{name: "día negativo", in: MonthlyReview{Kind: MonthlyKindDay, Day: intPtr(-1), Time: "09:00"}, wantErr: ErrInvalidMonthlyDay},
		{name: "day sin día", in: MonthlyReview{Kind: MonthlyKindDay, Time: "09:00"}, wantErr: ErrInvalidMonthlyDay},
		{name: "day con weekday de más", in: MonthlyReview{Kind: MonthlyKindDay, Day: intPtr(5), Weekday: weekdayPtr(time.Sunday), Time: "09:00"}, wantErr: ErrInvalidMonthlyReview},

		{name: "weekday negativo", in: MonthlyReview{Kind: MonthlyKindLastWeekday, Weekday: weekdayPtr(-1), Time: "09:00"}, wantErr: ErrInvalidMonthlyWeekday},
		{name: "weekday 7", in: MonthlyReview{Kind: MonthlyKindLastWeekday, Weekday: weekdayPtr(7), Time: "09:00"}, wantErr: ErrInvalidMonthlyWeekday},
		{name: "last_weekday sin weekday", in: MonthlyReview{Kind: MonthlyKindLastWeekday, Time: "09:00"}, wantErr: ErrInvalidMonthlyWeekday},
		{name: "last_weekday con day de más", in: MonthlyReview{Kind: MonthlyKindLastWeekday, Day: intPtr(5), Weekday: weekdayPtr(time.Monday), Time: "09:00"}, wantErr: ErrInvalidMonthlyReview},

		{name: "last_day con day de más", in: MonthlyReview{Kind: MonthlyKindLastDay, Day: intPtr(5), Time: "09:00"}, wantErr: ErrInvalidMonthlyReview},
		{name: "last_day con weekday de más", in: MonthlyReview{Kind: MonthlyKindLastDay, Weekday: weekdayPtr(time.Sunday), Time: "09:00"}, wantErr: ErrInvalidMonthlyReview},

		{name: "hora 24:00", in: MonthlyReview{Kind: MonthlyKindLastDay, Time: "24:00"}, wantErr: ErrInvalidMonthlyTime},
		{name: "minutos 60", in: MonthlyReview{Kind: MonthlyKindDay, Day: intPtr(1), Time: "09:60"}, wantErr: ErrInvalidMonthlyTime},
		{name: "hora sin cero", in: MonthlyReview{Kind: MonthlyKindDay, Day: intPtr(1), Time: "9:05"}, wantErr: ErrInvalidMonthlyTime},
		{name: "con segundos", in: MonthlyReview{Kind: MonthlyKindLastDay, Time: "09:05:00"}, wantErr: ErrInvalidMonthlyTime},
		{name: "hora vacía", in: MonthlyReview{Kind: MonthlyKindLastWeekday, Weekday: weekdayPtr(time.Monday)}, wantErr: ErrInvalidMonthlyTime},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := tt.in.Validate(); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestNormalizeNotebookLMURL(t *testing.T) {
	t.Parallel()
	const good = "https://notebooklm.google.com/notebook/abc"
	tests := []struct {
		name    string
		in      string
		want    string // "" si se espera nil
		wantErr error
	}{
		{name: "https absoluta", in: good, want: good},
		{name: "recorta espacios", in: "  " + good + "\t", want: good},
		{name: "vacía es sin enlace", in: ""},
		{name: "solo espacios es sin enlace", in: " \t "},
		{name: "http se rechaza", in: "http://notebooklm.google.com", wantErr: ErrInvalidNotebookLMURL},
		{name: "javascript se rechaza", in: "javascript:alert(1)", wantErr: ErrInvalidNotebookLMURL},
		{name: "relativa se rechaza", in: "/notebook/abc", wantErr: ErrInvalidNotebookLMURL},
		{name: "sin esquema se rechaza", in: "notebooklm.google.com", wantErr: ErrInvalidNotebookLMURL},
		{name: "sin host se rechaza", in: "https://", wantErr: ErrInvalidNotebookLMURL},
		{name: "espacio en el host se rechaza", in: "https://notebooklm google.com", wantErr: ErrInvalidNotebookLMURL},
		{name: "control se rechaza", in: "https://notebooklm.google.com/\x01", wantErr: ErrInvalidNotebookLMURL},
		{name: "2048 caracteres se aceptan", in: longURL(2048), want: longURL(2048)},
		{name: "2049 caracteres se rechazan", in: longURL(2049), wantErr: ErrInvalidNotebookLMURL},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := NormalizeNotebookLMURL(tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			switch {
			case tt.want == "" && tt.wantErr == nil && got != nil:
				t.Fatalf("got %q, want nil", *got)
			case tt.want != "" && (got == nil || *got != tt.want):
				t.Fatalf("got %v, want %q", got, tt.want)
			}
		})
	}
}

// longURL arma una https de n caracteres exactos.
func longURL(n int) string {
	const prefix = "https://notebooklm.google.com/"
	return prefix + strings.Repeat("a", n-len(prefix))
}

// El tope de secundarias va de 0 a 25; fuera de ese rango no se guarda.
func TestValidateMaxSecondaries(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		n       int
		wantErr error
	}{
		{name: "cero", n: 0},
		{name: "valor por defecto", n: DefaultMaxSecondaries},
		{name: "veinticinco", n: 25},
		{name: "negativo", n: -1, wantErr: ErrInvalidMaxSecondaries},
		{name: "veintiséis", n: 26, wantErr: ErrInvalidMaxSecondaries},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := ValidateMaxSecondaries(tt.n); !errors.Is(err, tt.wantErr) {
				t.Fatalf("ValidateMaxSecondaries(%d) = %v, want %v", tt.n, err, tt.wantErr)
			}
		})
	}
}
