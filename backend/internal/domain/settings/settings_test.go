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
