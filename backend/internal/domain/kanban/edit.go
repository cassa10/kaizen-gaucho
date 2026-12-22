package kanban

import "time"

// NormalizeActionDescription aplica a la descripción de una acción las reglas de la de un proyecto: recorta, admite hasta 5000 puntos de código, rechaza el NUL y guarda la vacía como nil (NULL). Solo cambia el error.
func NormalizeActionDescription(raw string) (*string, error) {
	desc, err := NormalizeProjectDescription(raw)
	if err != nil {
		return nil, ErrInvalidActionDescription
	}
	return desc, nil
}

// ValidateDay exige una fecha de calendario AAAA-MM-DD, como la de action_date. Un día que no existe, como 2026-02-30, es inválido.
func ValidateDay(day string) error {
	if _, err := time.Parse(time.DateOnly, day); err != nil {
		return ErrInvalidActionDate
	}
	return nil
}
