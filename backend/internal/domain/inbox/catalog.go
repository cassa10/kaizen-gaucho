package inbox

import "time"

// ContextColor es la clave de la paleta de un contexto (RN-51). Se guarda la clave, no un hex: cada interfaz pone su color.
type ContextColor string

// La paleta es cerrada: siete claves (RN-51).
const (
	ColorRed     ContextColor = "red"
	ColorGreen   ContextColor = "green"
	ColorYellow  ContextColor = "yellow"
	ColorCeleste ContextColor = "celeste"
	ColorViolet  ContextColor = "violet"
	ColorLeather ContextColor = "leather"
	ColorStone   ContextColor = "stone"
)

// ContextColors es la paleta completa, en el orden de la interfaz.
var ContextColors = []ContextColor{ColorRed, ColorGreen, ColorYellow, ColorCeleste, ColorViolet, ColorLeather, ColorStone}

// DefaultContextColor es el color de un contexto que no eligió uno (RN-51).
const DefaultContextColor = ColorStone

// Context es un contexto de Acción Siguiente: código estable, nombre visible y color de la paleta.
type Context struct {
	ID       string
	Code     string
	Name     string
	Color    ContextColor
	IsSystem bool
}

// Segment es una gran división de la vida, como Trabajo o Personal.
type Segment struct {
	ID        string
	Name      string
	SortOrder int
}

type ProjectStatus string

// Con el Inbox un proyecto nace activo o en futuro (RN-01, CA-16). paused (En Pausa, RN-46) y los estados de cierre completed y archived (RN-30) no se crean: se llega a ellos desde la gestión.
const (
	ProjectActive    ProjectStatus = "active"
	ProjectPaused    ProjectStatus = "paused"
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
	AreaID         *string    // área propia a la que aporta (RN-57); nil: sin vínculo
	GoalID         *string    // objetivo propio de esa misma área (RN-57); nil: sin objetivo; nunca tiene valor con AreaID nil
	TargetDate     *time.Time // fecha de calendario guardada como instante del inicio del día local (ADR-0014); nil: sin fecha objetivo. La app aplica la zona
	ActionsTotal   int
	ActionsDone    int
	ActionsSomeday int // acciones abiertas en Algún día (RN-45): no cuentan como próxima acción
}

// Postponement es una postergación de la fecha objetivo de un proyecto (RN-47). Las fechas son el inicio del día local del usuario (ADR-0014).
type Postponement struct {
	ID           string
	PreviousDate time.Time
	NewDate      time.Time
	Reason       string
	PostponedAt  time.Time
}

// ProjectDetail es un Proyecto con sus Acciones Siguientes (abiertas primero, luego hechas) y su historial de postergaciones, de la más vieja a la más nueva.
type ProjectDetail struct {
	Project       Project
	Actions       []NextAction
	Postponements []Postponement
}

// SegmentSeed y ContextSeed son lo que se siembra por usuario la primera vez que se usa el Inbox, los contextos o los segmentos.
type SegmentSeed struct {
	Name      string
	SortOrder int
}

type ContextSeed struct {
	Code      string
	Name      string
	Color     ContextColor
	SortOrder int
}

var DefaultSegments = []SegmentSeed{
	{Name: "Trabajo", SortOrder: 1},
	{Name: "Personal", SortOrder: 2},
}

// DefaultContexts son los siete contextos predefinidos del glosario. El código es estable; el nombre es el de la interfaz.
var DefaultContexts = []ContextSeed{
	{Code: "rock", Name: "Roca", Color: ColorRed, SortOrder: 1},
	{Code: "under_10_min", Name: "Menos de 10 min", Color: ColorGreen, SortOrder: 2},
	{Code: "out_of_home", Name: "Fuera de Casa", Color: ColorYellow, SortOrder: 3},
	{Code: DelegateContextCode, Name: "Delegar", Color: ColorViolet, SortOrder: 4},
	{Code: "computer", Name: "Compu", Color: ColorCeleste, SortOrder: 5},
	{Code: "read_review", Name: "Leer/Revisar", Color: ColorLeather, SortOrder: 6},
	{Code: "someday_maybe", Name: "Algún día/Tal vez", Color: ColorStone, SortOrder: 7},
}
