package goal

import (
	"errors"
	"strings"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
)

func ptr(n int) *int { return &n }

func TestValidate(t *testing.T) {
	const area = "0190a5d4-0000-7000-8000-000000000001"
	for _, tc := range []struct {
		name string
		in   Goal
		want []error // todos los errores que tiene que traer; vacío si es válido
	}{
		{"trimestral", Goal{Title: "Correr 10k", AreaID: area, Horizon: Quarter, Quarter: ptr(1), Year: ptr(2026)}, nil},
		{"trimestral en los bordes", Goal{Title: "x", AreaID: area, Horizon: Quarter, Quarter: ptr(4), Year: ptr(2100)}, nil},
		{"mediano plazo", Goal{Title: "x", AreaID: area, Horizon: MediumTerm}, nil},
		{"largo plazo", Goal{Title: "x", AreaID: area, Horizon: LongTerm}, nil},
		{"título de 200 caracteres", Goal{Title: strings.Repeat("á", 200), AreaID: area, Horizon: LongTerm}, nil},
		{"título vacío", Goal{Title: " \t", AreaID: area, Horizon: LongTerm}, []error{inbox.ErrInvalidTitle}},
		{"título con NUL", Goal{Title: "a\x00", AreaID: area, Horizon: LongTerm}, []error{inbox.ErrInvalidTitle}},
		{"título largo antes de recortar", Goal{Title: strings.Repeat("a", 200) + " ", AreaID: area, Horizon: LongTerm}, []error{inbox.ErrInvalidTitle}},
		{"sin área", Goal{Title: "x", Horizon: LongTerm}, []error{ErrArea}},
		{"horizonte vacío", Goal{Title: "x", AreaID: area}, []error{ErrHorizon}},
		{"horizonte desconocido", Goal{Title: "x", AreaID: area, Horizon: "yearly"}, []error{ErrHorizon}},
		{"trimestral sin trimestre ni año", Goal{Title: "x", AreaID: area, Horizon: Quarter}, []error{ErrQuarter, ErrYear}},
		{"trimestre 0", Goal{Title: "x", AreaID: area, Horizon: Quarter, Quarter: ptr(0), Year: ptr(2026)}, []error{ErrQuarter}},
		{"trimestre 5", Goal{Title: "x", AreaID: area, Horizon: Quarter, Quarter: ptr(5), Year: ptr(2026)}, []error{ErrQuarter}},
		{"año 1999", Goal{Title: "x", AreaID: area, Horizon: Quarter, Quarter: ptr(1), Year: ptr(1999)}, []error{ErrYear}},
		{"año 2101", Goal{Title: "x", AreaID: area, Horizon: Quarter, Quarter: ptr(1), Year: ptr(2101)}, []error{ErrYear}},
		{"mediano plazo con trimestre", Goal{Title: "x", AreaID: area, Horizon: MediumTerm, Quarter: ptr(1)}, []error{ErrQuarter}},
		{"largo plazo con año", Goal{Title: "x", AreaID: area, Horizon: LongTerm, Year: ptr(2026)}, []error{ErrYear}},
		{"todo inválido", Goal{Title: "", Horizon: Quarter}, []error{inbox.ErrInvalidTitle, ErrArea, ErrQuarter, ErrYear}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.in.Validate()
			if len(tc.want) == 0 {
				if err != nil || got.Title != strings.TrimSpace(tc.in.Title) {
					t.Fatal(got, err)
				}
				return
			}
			for _, want := range tc.want {
				if !errors.Is(err, want) {
					t.Fatalf("falta %v en %v", want, err)
				}
			}
			if u, ok := err.(interface{ Unwrap() []error }); !ok || len(u.Unwrap()) != len(tc.want) {
				t.Fatalf("errores = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestValidateTrimsTitle(t *testing.T) {
	g, err := (Goal{Title: "  Correr  ", AreaID: "a", Horizon: LongTerm}).Validate()
	if err != nil || g.Title != "Correr" {
		t.Fatal(g, err)
	}
}
