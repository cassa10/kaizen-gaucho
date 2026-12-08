package inbox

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

// Con el Inbox un proyecto nace activo o en futuro (RN-01, CA-16).
const (
	ProjectActive ProjectStatus = "active"
	ProjectFuture ProjectStatus = "future"
)

// ParseProjectStatus acepta solo active y future. Cualquier otro valor responde ErrInvalidProjectStatus.
func ParseProjectStatus(raw string) (ProjectStatus, error) {
	switch s := ProjectStatus(raw); s {
	case ProjectActive, ProjectFuture:
		return s, nil
	}
	return "", ErrInvalidProjectStatus
}

// Project es un proyecto creado desde el Inbox (RN-01, CA-16). En E3 no hay lectura de proyectos: su gestión llega en E6.
type Project struct {
	ID        string
	UserID    string
	SegmentID string
	Title     string
	Status    ProjectStatus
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
	{Code: "delegate", Name: "Delegar", SortOrder: 4},
	{Code: "computer", Name: "Compu", SortOrder: 5},
	{Code: "read_review", Name: "Leer/Revisar", SortOrder: 6},
	{Code: "someday_maybe", Name: "Algún día/Tal vez", SortOrder: 7},
}

// PickDefaultSegment devuelve el segmento de defaultID si está entre los segmentos; si no, el de menor sort_order. Devuelve false si no hay segmentos.
func PickDefaultSegment(segs []Segment, defaultID string) (Segment, bool) {
	if len(segs) == 0 {
		return Segment{}, false
	}
	best := segs[0]
	for _, s := range segs {
		if s.ID == defaultID {
			return s, true
		}
		if s.SortOrder < best.SortOrder {
			best = s
		}
	}
	return best, true
}
