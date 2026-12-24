package inbox

import (
	"strings"
	"time"
)

// Outcome es el destino que elige el Usuario al procesar un ítem (RN-01.a).
type Outcome string

const (
	OutcomeDoneNow    Outcome = "done_now"
	OutcomeNextAction Outcome = "next_action"
	OutcomeProject    Outcome = "project"
	OutcomeReminder   Outcome = "reminder"
	OutcomeReading    Outcome = "reading"
	OutcomeNote       Outcome = "note"
	OutcomeDiscarded  Outcome = "discarded"
)

// ParseOutcome acepta los destinos conocidos.
func ParseOutcome(raw string) (Outcome, error) {
	switch o := Outcome(raw); o {
	case OutcomeDoneNow, OutcomeNextAction, OutcomeProject, OutcomeReminder, OutcomeReading, OutcomeNote, OutcomeDiscarded:
		return o, nil
	}
	return "", ErrInvalidOutcome
}

// outcomeFields dice qué campos admite cada outcome. Un campo admitido es obligatorio, salvo url; uno no admitido no puede venir.
type outcomeFields struct{ segment, context, projectStatus, reminder, url bool }

var outcomeFieldRules = map[Outcome]outcomeFields{
	OutcomeDoneNow:    {},
	OutcomeNextAction: {segment: true, context: true},
	OutcomeProject:    {segment: true, projectStatus: true},
	OutcomeReminder:   {segment: true, context: true, reminder: true},
	OutcomeReading:    {url: true},
	OutcomeNote:       {url: true},
	OutcomeDiscarded:  {},
}

// Horas de aviso de un recordatorio: omitidas valen DefaultWarnBeforeHours; van de 0 a MaxWarnBeforeHours (30 días).
const (
	DefaultWarnBeforeHours = 24
	MaxWarnBeforeHours     = 720
)

// Decision es el procesamiento ya validado: el outcome y solo los campos que admite. Un campo vacío es un campo ausente.
type Decision struct {
	Outcome         Outcome
	SegmentID       string
	ContextID       string
	ProjectStatus   ProjectStatus // solo en project
	ReminderAt      time.Time     // solo en reminder; cero en los demás
	WarnBeforeHours int           // solo en reminder; cero en los demás
	URL             string        // solo en reading y note, opcional; vacío es sin enlace
}

// NewDecision valida el outcome y los campos según lo que admite cada outcome (RN-01). reminderAt va en RFC 3339 con offset; warnBeforeHours nil es ausente (en reminder vale DefaultWarnBeforeHours). url solo se valida como enlace al armar lo que se crea.
func NewDecision(outcome, segmentID, contextID, projectStatus, reminderAt string, warnBeforeHours *int, url string) (Decision, error) {
	o, err := ParseOutcome(outcome)
	if err != nil {
		return Decision{}, err
	}
	rules := outcomeFieldRules[o]
	if err := checkField(segmentID != "", rules.segment, ErrSegmentRequired, ErrSegmentNotAllowed); err != nil {
		return Decision{}, err
	}
	if err := checkField(contextID != "", rules.context, ErrContextRequired, ErrContextNotAllowed); err != nil {
		return Decision{}, err
	}
	if err := checkField(projectStatus != "", rules.projectStatus, ErrProjectStatusRequired, ErrProjectStatusNotAllowed); err != nil {
		return Decision{}, err
	}
	if err := checkField(reminderAt != "", rules.reminder, ErrReminderRequired, ErrReminderNotAllowed); err != nil {
		return Decision{}, err
	}
	// Las horas de aviso son opcionales: no pasan por checkField, que exige lo admitido.
	if warnBeforeHours != nil && !rules.reminder {
		return Decision{}, ErrWarnBeforeHoursNotAllowed
	}
	// Un enlace en blanco es un campo ausente.
	url = strings.TrimSpace(url)
	if url != "" && !rules.url {
		return Decision{}, ErrURLNotAllowed
	}
	d := Decision{Outcome: o, SegmentID: segmentID, ContextID: contextID, URL: url}
	if projectStatus != "" {
		ps, err := ParseProjectStatus(projectStatus)
		if err != nil {
			return Decision{}, err
		}
		d.ProjectStatus = ps
	}
	if reminderAt != "" {
		t, err := time.Parse(time.RFC3339, reminderAt)
		if err != nil {
			return Decision{}, ErrInvalidReminder
		}
		d.ReminderAt = t
		d.WarnBeforeHours = DefaultWarnBeforeHours
	}
	if warnBeforeHours != nil {
		if *warnBeforeHours < 0 || *warnBeforeHours > MaxWarnBeforeHours {
			return Decision{}, ErrInvalidWarnBeforeHours
		}
		d.WarnBeforeHours = *warnBeforeHours
	}
	return d, nil
}

// checkField exige el campo si el outcome lo admite y lo rechaza si no.
func checkField(present, allowed bool, missing, notAllowed error) error {
	if allowed && !present {
		return missing
	}
	if !allowed && present {
		return notAllowed
	}
	return nil
}

// CreatesNextAction indica si el outcome crea una Acción Siguiente: next_action y reminder (RN-01).
func (d Decision) CreatesNextAction() bool {
	return d.Outcome == OutcomeNextAction || d.Outcome == OutcomeReminder
}

// CreatesProject indica si el outcome crea un Proyecto (RN-01, CA-16).
func (d Decision) CreatesProject() bool {
	return d.Outcome == OutcomeProject
}

// NextAction es la Acción Siguiente que crea un procesamiento. Los campos opcionales son punteros, como en identidad.
// ProjectID y SegmentName los llena solo la lectura del Kanban; el procesamiento no los escribe.
type NextAction struct {
	ID              string
	UserID          string
	Title           string
	Description     *string   // texto plano; nil si la acción no tiene descripción
	UpdatedAt       time.Time // versión leída por el tablero antes de editar
	ContextID       string
	SegmentID       string
	SegmentName     string
	ProjectID       *string
	Done            bool
	IsReminder      bool
	Someday         bool // Algún día/Tal vez (RN-45): fuera de todo lo activo
	ReminderAt      *time.Time
	WarnBeforeHours int        // horas de aviso antes de ReminderAt; solo se usa en recordatorios (el resto guarda el defecto)
	ActionDate      *time.Time // inicio del día local de la fecha "para hoy". Nil sin fecha. La escribe el Kanban, no el procesamiento.
	// Delegation es la persona y la fecha de seguimiento de Delegar (RN-37). Nil: la base guarda NULL en los dos campos.
	Delegation *Delegation
}

// NextAction arma la Acción Siguiente con el título del ítem, el contexto y el segmento. Solo vale si CreatesNextAction.
func (d Decision) NextAction(id string, item Item, seg Segment, c Context) NextAction {
	// Una acción que no es recordatorio guarda el aviso por defecto, como el defecto de la columna (no se usa).
	na := NextAction{ID: id, UserID: item.UserID, Title: item.Title, ContextID: c.ID, SegmentID: seg.ID, WarnBeforeHours: DefaultWarnBeforeHours}
	if d.Outcome == OutcomeReminder {
		na.IsReminder = true
		na.ReminderAt = &d.ReminderAt
		na.WarnBeforeHours = d.WarnBeforeHours
	}
	return na
}

// Project arma el Proyecto que crea el procesamiento: título del ítem, segmento dado y el estado elegido. Solo vale si CreatesProject.
func (d Decision) Project(id string, item Item, seg Segment) Project {
	return Project{ID: id, UserID: item.UserID, SegmentID: seg.ID, Title: item.Title, Status: d.ProjectStatus}
}

// CreatesSavedItem indica si el outcome crea una lectura o una nota (RN-01).
func (d Decision) CreatesSavedItem() bool {
	return d.Outcome == OutcomeReading || d.Outcome == OutcomeNote
}
