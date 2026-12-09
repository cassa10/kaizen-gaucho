package kanban

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
)

// maxProjectTitleRunes es el largo máximo del título de un proyecto, en puntos de código.
const maxProjectTitleRunes = 120

// ValidateProjectTitle quita los espacios de los extremos y exige entre 1 y 120 puntos de código. Rechaza el NUL: PostgreSQL no lo admite en text.
func ValidateProjectTitle(raw string) (string, error) {
	title := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(title); n < 1 || n > maxProjectTitleRunes || strings.ContainsRune(title, 0) {
		return "", ErrInvalidProjectTitle
	}
	return title, nil
}

// ParseNewProjectStatus es el estado con el que se crea un proyecto: vacío es active; solo se admiten active y future (RN-30).
func ParseNewProjectStatus(raw string) (inbox.ProjectStatus, error) {
	if raw == "" {
		return inbox.ProjectActive, nil
	}
	s, err := inbox.ParseProjectStatus(raw)
	if err != nil {
		return "", ErrInvalidProjectStatus
	}
	return s, nil
}

// ParseProjectStatusFilter acepta los cuatro estados de un proyecto para filtrar el listado.
func ParseProjectStatusFilter(raw string) (inbox.ProjectStatus, error) {
	switch s := inbox.ProjectStatus(raw); s {
	case inbox.ProjectActive, inbox.ProjectFuture, inbox.ProjectCompleted, inbox.ProjectArchived:
		return s, nil
	}
	return "", ErrInvalidProjectStatus
}

// IsClosing dice si el estado es de cierre (RN-30): completed y archived.
func IsClosing(status inbox.ProjectStatus) bool {
	return status == inbox.ProjectCompleted || status == inbox.ProjectArchived
}

// CheckClosure exige confirmación para cerrar un proyecto con acciones abiertas (RN-31). Con un destino que no cierra, closeOpen se ignora.
func CheckClosure(target inbox.ProjectStatus, openActions int, closeOpen bool) error {
	if IsClosing(target) && openActions > 0 && !closeOpen {
		return OpenActionsError{Count: openActions}
	}
	return nil
}

// NormalizeProjectDescription quita los espacios de los extremos; la descripción vacía es nil (NULL). Sin tope de largo. Rechaza el NUL: PostgreSQL no lo admite en text.
func NormalizeProjectDescription(raw string) (*string, error) {
	desc := strings.TrimSpace(raw)
	if strings.ContainsRune(desc, 0) {
		return nil, ErrInvalidProjectDescription
	}
	if desc == "" {
		return nil, nil
	}
	return &desc, nil
}

// ParseTargetDate lee una fecha de calendario AAAA-MM-DD; vacía es nil (sin fecha objetivo).
func ParseTargetDate(raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	t, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		return nil, ErrInvalidTargetDate
	}
	return &t, nil
}
