package habit

import "testing"

func TestSuggestionFor(t *testing.T) {
	for _, tt := range []struct {
		name      string
		frequency Frequency
		goal      int
		completed int
		want      *Suggestion
	}{
		{"semanal 3 con 4 de 12 sugiere", Weekly, 3, 4, &Suggestion{4, 12}},
		{"semanal 3 con 6 de 12 es el 50 % exacto", Weekly, 3, 6, nil},
		{"semanal 3 con 7 no sugiere", Weekly, 3, 7, nil},
		{"semanal 3 sin cumplir sugiere", Weekly, 3, 0, &Suggestion{0, 12}},
		{"mensual 5 con 2 de 5 sugiere", Monthly, 5, 2, &Suggestion{2, 5}},
		{"mensual 5 con 3 de 5 no sugiere", Monthly, 5, 3, nil},
		{"mensual par en la mitad exacta no sugiere", Monthly, 4, 2, nil},
		{"mensual par debajo de la mitad sugiere", Monthly, 4, 1, &Suggestion{1, 4}},
		{"mensual 1 sin cumplir no sugiere", Monthly, 1, 0, nil},
		{"más cumplidos que los esperados no sugiere", Weekly, 1, 9, nil},
	} {
		if got := SuggestionFor(tt.frequency, tt.goal, tt.completed); !equalSuggestion(got, tt.want) {
			t.Errorf("%s: SuggestionFor(%s, %d, %d) = %+v; se esperaba %+v", tt.name, tt.frequency, tt.goal, tt.completed, got, tt.want)
		}
	}
}

func equalSuggestion(a, b *Suggestion) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
