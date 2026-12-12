// Package kanban tiene las reglas del Kanban por contexto (E4): filtros del tablero, lote de hechas y contextos propios. Sin imports de infraestructura.
package kanban

import "github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"

// Filter acota las acciones del tablero por segmento y por proyecto. Un campo nil no filtra. ShowPaused muestra las acciones de proyectos En Pausa (RN-46); en false, su valor por defecto, el tablero las oculta.
type Filter struct {
	SegmentID  *string
	ProjectID  *string
	ShowPaused bool
}

// Group es un contexto del usuario con sus Acciones Siguientes abiertas: una columna del tablero.
type Group struct {
	Context inbox.Context
	Actions []inbox.NextAction
}

// GroupByContext arma una columna por contexto, en el orden dado, y pone cada acción en la columna de su contexto. Una acción cuyo contexto no está en la lista se descarta.
func GroupByContext(contexts []inbox.Context, actions []inbox.NextAction) []Group {
	groups := make([]Group, len(contexts))
	index := make(map[string]int, len(contexts))
	for i, c := range contexts {
		groups[i] = Group{Context: c, Actions: []inbox.NextAction{}}
		index[c.ID] = i
	}
	for _, a := range actions {
		if i, ok := index[a.ContextID]; ok {
			groups[i].Actions = append(groups[i].Actions, a)
		}
	}
	return groups
}
