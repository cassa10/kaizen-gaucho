package inbox

import (
	"strings"
	"time"
	"unicode/utf8"
)

// DelegateContextCode es el código del contexto de sistema Delegar (RN-37).
const DelegateContextCode = "delegate"

// maxDelegatedToRunes es el largo máximo de la persona delegada, en puntos de código, contado antes de recortar (RN-37: 1 a 200 caracteres).
const maxDelegatedToRunes = 200

// Delegation es la delegación de una Acción Siguiente: la persona y la fecha de seguimiento, solo fecha sin hora (RN-37).
type Delegation struct {
	To       string
	FollowUp time.Time
}

// NewDelegation valida la delegación según el contexto y si el ítem es recordatorio (RN-37). Un campo está enviado si su puntero no es nil. Solo Delegar, sin recordatorio, admite los campos y exige los dos. Un recordatorio en Delegar responde ErrReminderNotDelegable, con o sin campos. Sin campos fuera de Delegar no hay delegación: nil, nil.
func NewDelegation(contextCode string, isReminder bool, to, followUp *string) (*Delegation, error) {
	sent := to != nil || followUp != nil
	// Un recordatorio no se delega: en Delegar responde 422 con o sin campos (RN-37).
	if isReminder && contextCode == DelegateContextCode {
		return nil, ErrReminderNotDelegable
	}
	if isReminder || contextCode != DelegateContextCode {
		if sent {
			return nil, ErrDelegationNotAllowed
		}
		return nil, nil
	}
	// Si faltan las dos, responde la persona.
	if to == nil {
		return nil, ErrDelegatedToRequired
	}
	if followUp == nil {
		return nil, ErrFollowUpDateRequired
	}
	name := strings.TrimSpace(*to)
	if utf8.RuneCountInString(*to) > maxDelegatedToRunes || name == "" || strings.ContainsRune(name, 0) {
		return nil, ErrInvalidDelegatedTo
	}
	date, err := time.Parse(time.DateOnly, *followUp)
	if err != nil {
		return nil, ErrInvalidFollowUpDate
	}
	return &Delegation{To: name, FollowUp: date}, nil
}
