package inbox

import "time"

// Context es un contexto de Acción Siguiente: código estable y nombre visible.
type Context struct {
	ID       string
	Code     string
	Name     string
	IsSystem bool
}

// Segment es una gran división de la vida, como Trabajo o Personal.
type Segment struct {
	ID        string
	Name      string
	SortOrder int
}

type ProjectStatus string

// Con el Inbox un proyecto nace activo o en futuro (RN-01, CA-16). completed y archived son los estados de cierre (RN-30): solo se leen, no se crean.
const (
	ProjectActive    ProjectStatus = "active"
	ProjectFuture    ProjectStatus = "future"
	ProjectCompleted ProjectStatus = "completed"
	ProjectArchived  ProjectStatus = "archived"
)

// ParseProjectStatus acepta solo active y future. Cualquier otro valor responde ErrInvalidProjectStatus.
func ParseProjectStatus(raw string) (ProjectStatus, error) {
	switch s := ProjectStatus(raw); s {
	case ProjectActive, ProjectFuture:
		return s, nil
	}
	return "", ErrInvalidProjectStatus
}

// Project es un proyecto creado desde el Inbox (RN-01, CA-16) o desde el alta de proyectos. El Kanban lee proyectos desde E4.
// ActionsTotal y ActionsDone los llena solo el listado (RN-32); el procesamiento y el alta los dejan en cero.
type Project struct {
	ID             string
	UserID         string
	SegmentID      string
	Title          string
	Status         ProjectStatus
	Description    *string    // nil: sin descripción
	TargetDate     *time.Time // fecha de calendario guardada como instante del inicio del día local (ADR-0014); nil: sin fecha objetivo. La app aplica la zona
	ActionsTotal   int
	ActionsDone    int
	ActionsSomeday int // acciones abiertas en Algún día (RN-45): no cuentan como próxima acción
}

// ProjectDetail es un Proyecto con sus Acciones Siguientes: abiertas primero, luego hechas.
type ProjectDetail struct {
	Project Project
	Actions []NextAction
}

// SegmentSeed y ContextSeed son lo que se siembra por usuario la primera vez que se usa el Inbox, los contextos o los segmentos.
type SegmentSeed struct {
	Name      string
	SortOrder int
}

type ContextSeed struct {
	Code      string
	Name      string
	SortOrder int
}

var DefaultSegments = []SegmentSeed{
	{Name: "Trabajo", SortOrder: 1},
	{Name: "Personal", SortOrder: 2},
}

// DefaultContexts son los siete contextos predefinidos del glosario. El código es estable; el nombre es el de la interfaz.
var DefaultContexts = []ContextSeed{
	{Code: "rock", Name: "Roca", SortOrder: 1},
	{Code: "under_10_min", Name: "Menos de 10 min", SortOrder: 2},
	{Code: "out_of_home", Name: "Fuera de Casa", SortOrder: 3},
	{Code: DelegateContextCode, Name: "Delegar", SortOrder: 4},
	{Code: "computer", Name: "Compu", SortOrder: 5},
	{Code: "read_review", Name: "Leer/Revisar", SortOrder: 6},
	{Code: "someday_maybe", Name: "Algún día/Tal vez", SortOrder: 7},
}
