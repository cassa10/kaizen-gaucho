package habit

// Suggestion sugiere ajustar el objetivo: el cumplimiento de los últimos 28 días quedó por debajo del 50 % (RN-61).
type Suggestion struct {
	CompletedDays int
	ExpectedDays  int
}

// SuggestionFor devuelve la sugerencia o nil. Con meta mensual de 1 día nunca se sugiere (RN-61).
func SuggestionFor(frequency Frequency, goalDays, completedDays int) *Suggestion {
	expected := goalDays
	if frequency == Weekly {
		expected = 4 * goalDays
	}
	if frequency == Monthly && goalDays == 1 || completedDays*2 >= expected {
		return nil
	}
	return &Suggestion{CompletedDays: completedDays, ExpectedDays: expected}
}
