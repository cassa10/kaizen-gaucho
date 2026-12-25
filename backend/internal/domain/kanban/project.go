package kanban

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
)

// maxProjectTitleRunes es el largo máximo del título de un proyecto, en puntos de código.
const maxProjectTitleRunes = 200

// maxProjectDescriptionRunes es el largo máximo de la descripción de un proyecto, en puntos de código.
const maxProjectDescriptionRunes = 5000

// maxPostponementReasonRunes es el largo máximo del motivo de una postergación, en puntos de código.
const maxPostponementReasonRunes = 500

// ValidateProjectTitle quita los espacios de los extremos y exige entre 1 y 200 puntos de código. Rechaza el NUL: PostgreSQL no lo admite en text.
func ValidateProjectTitle(raw string) (string, error) {
	title := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(title); n < 1 || n > maxProjectTitleRunes || strings.ContainsRune(title, 0) {
		return "", ErrInvalidProjectTitle
	}
	return title, nil
}

// ParseNewProjectStatus es el estado con el que se crea un proyecto: solo se admiten active y future (RN-30). El vacío es inválido; el estado ausente lo resuelve el caso de uso.
func ParseNewProjectStatus(raw string) (inbox.ProjectStatus, error) {
	s, err := inbox.ParseProjectStatus(raw)
	if err != nil {
		return "", ErrInvalidProjectStatus
	}
	return s, nil
}

// ParseProjectStatusFilter acepta los cinco estados de un proyecto, En Pausa incluido (RN-46), para filtrar el listado y para cambiar el estado.
func ParseProjectStatusFilter(raw string) (inbox.ProjectStatus, error) {
	switch s := inbox.ProjectStatus(raw); s {
	case inbox.ProjectActive, inbox.ProjectPaused, inbox.ProjectFuture, inbox.ProjectCompleted, inbox.ProjectArchived:
		return s, nil
	}
	return "", ErrInvalidProjectStatus
}

// StatusAfterNewAction es el estado de un proyecto después de crearle una Acción Siguiente: un proyecto En Pausa vuelve a active (RN-46); cualquier otro conserva el suyo.
func StatusAfterNewAction(status inbox.ProjectStatus) inbox.ProjectStatus {
	if status == inbox.ProjectPaused {
		return inbox.ProjectActive
	}
	return status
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

// NormalizeProjectDescription quita los espacios de los extremos; la descripción vacía es nil (NULL). Admite hasta 5000 puntos de código. Rechaza el NUL: PostgreSQL no lo admite en text.
func NormalizeProjectDescription(raw string) (*string, error) {
	desc := strings.TrimSpace(raw)
	if utf8.RuneCountInString(desc) > maxProjectDescriptionRunes || strings.ContainsRune(desc, 0) {
		return nil, ErrInvalidProjectDescription
	}
	if desc == "" {
		return nil, nil
	}
	return &desc, nil
}

// ParseTargetDate lee una fecha de calendario AAAA-MM-DD. La fecha ausente (sin fecha objetivo) la resuelve el caso de uso: la vacía es inválida.
// Solo valida: devuelve medianoche UTC y el caso de uso la convierte con StartOfDay (ADR-0014).
func ParseTargetDate(raw string) (*time.Time, error) {
	t, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		return nil, ErrInvalidTargetDate
	}
	return &t, nil
}

// ValidatePostponementReason quita los espacios de los extremos y exige entre 1 y 500 puntos de código (RN-47). Rechaza el NUL: PostgreSQL no lo admite en text.
func ValidatePostponementReason(raw string) (string, error) {
	reason := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(reason); n < 1 || n > maxPostponementReasonRunes || strings.ContainsRune(reason, 0) {
		return "", ErrInvalidPostponementReason
	}
	return reason, nil
}

// CheckPostponement exige que el proyecto tenga fecha objetivo (current) y que la nueva (next) sea estrictamente posterior (RN-47). Sin fecha: ErrNoTargetDate; una fecha igual o anterior: ErrInvalidPostponementDate.
func CheckPostponement(current *time.Time, next time.Time) error {
	if current == nil {
		return ErrNoTargetDate
	}
	if !next.After(*current) {
		return ErrInvalidPostponementDate
	}
	return nil
}

// CheckFutureOrder exige que requested sea exactamente la Bolsa actual del usuario (current): los mismos proyectos, sin repetir ni faltar. El orden de requested es el pedido. Otra cosa es ErrInvalidFutureOrder.
func CheckFutureOrder(requested, current []string) error {
	if len(requested) != len(current) {
		return ErrInvalidFutureOrder
	}
	pending := make(map[string]struct{}, len(current))
	for _, id := range current {
		pending[id] = struct{}{}
	}
	for _, id := range requested {
		// Con el mismo largo, un id repetido deja a otro sin tachar: la segunda aparición ya no está pendiente.
		if _, ok := pending[id]; !ok {
			return ErrInvalidFutureOrder
		}
		delete(pending, id)
	}
	return nil
}

// ValidateProjectLink aplica lo que se ve sin consultar la base del vínculo de un proyecto (RN-57). Cada lista es obligatoria (nil: no vino) y no repite ids; un id vacío es uno que el borde no pudo canonizar, y un objetivo exige al menos un área. Junta los errores de los dos campos. Que las áreas y los objetivos sean propios, y cada objetivo de una de esas áreas, lo resuelve el repositorio.
func ValidateProjectLink(areaIDs, goalIDs []string) error {
	var areaErr, goalErr error
	if !validLinkIDs(areaIDs) {
		areaErr = ErrInvalidLinkArea
	}
	if !validLinkIDs(goalIDs) || (len(goalIDs) > 0 && len(areaIDs) == 0) {
		goalErr = ErrInvalidLinkGoal
	}
	return errors.Join(areaErr, goalErr)
}

func validLinkIDs(ids []string) bool {
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if _, repeated := seen[id]; repeated || id == "" {
			return false
		}
		seen[id] = struct{}{}
	}
	return ids != nil
}
