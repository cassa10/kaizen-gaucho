//go:build integration

package postgres

import (
	"errors"
	"reflect"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/ids"
)

// projectNote crea una nota de la cuenta y la vincula al proyecto.
func projectNote(t *testing.T, e *testEnv, user, project string) string {
	t.Helper()
	repo := NewReadingRepository(e.pool)
	note, err := repo.SaveNote(t.Context(), user, reading.Note{Title: "Nota"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.PlaceNote(t.Context(), user, note.ID, reading.Place{Type: reading.PlaceProject, ID: &project}); err != nil {
		t.Fatal(err)
	}
	return note.ID
}

func notesByID(t *testing.T, e *testEnv, user string) map[string]reading.Note {
	t.Helper()
	list, err := NewReadingRepository(e.pool).ListNotes(t.Context(), user)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]reading.Note{}
	for _, n := range list {
		byID[n.ID] = n
	}
	return byID
}

func TestCloseProjectMovesNotes(t *testing.T) {
	e := newTestEnv(t)
	ctx := t.Context()
	user := e.newUser(identidad.RoleMember).ID
	repo := NewKanbanRepository(e.pool, ids.Generator{})
	targets := placeTargets(t, e, user)
	project := targets[reading.PlaceProject]
	toArea, toResource := projectNote(t, e, user, project), projectNote(t, e, user, project)
	toArchive, undecided := projectNote(t, e, user, project), projectNote(t, e, user, project)
	archived := projectNote(t, e, user, project)
	if _, err := NewReadingRepository(e.pool).PlaceNote(ctx, user, archived, placeTo(reading.PlaceArchive, targets)); err != nil {
		t.Fatal(err)
	}
	if notesByID(t, e, user)[undecided].Pending {
		t.Fatal("pendiente con el proyecto abierto")
	}

	check := func(pending bool) {
		t.Helper()
		notes := notesByID(t, e, user)
		for id, kind := range map[string]reading.PlaceType{toArea: reading.PlaceArea, toResource: reading.PlaceResource, toArchive: reading.PlaceArchive, undecided: reading.PlaceProject, archived: reading.PlaceArchive} {
			target := targets[kind]
			if kind == reading.PlaceArchive { // el origen se conserva
				target = project
			}
			n := notes[id]
			if n.Place.Type != kind || n.Place.ID == nil || *n.Place.ID != target || n.Pending != (pending && id == undecided) {
				t.Fatalf("nota %s: %+v, want %s %s", id, n, kind, target)
			}
		}
	}
	moves := []reading.NoteMove{
		{ID: toArea, Place: placeTo(reading.PlaceArea, targets)},
		{ID: toResource, Place: placeTo(reading.PlaceResource, targets)},
		{ID: toArchive, Place: placeTo(reading.PlaceArchive, targets)},
	}
	if _, err := repo.UpdateProjectStatus(ctx, user, project, inbox.ProjectCompleted, false, moves); err != nil {
		t.Fatal(err)
	}
	check(true)
	if _, err := repo.UpdateProjectStatus(ctx, user, project, inbox.ProjectActive, false, nil); err != nil {
		t.Fatal(err)
	}
	check(false)
	// Cerrar sin notas las deja vinculadas.
	if _, err := repo.UpdateProjectStatus(ctx, user, project, inbox.ProjectArchived, false, nil); err != nil {
		t.Fatal(err)
	}
	check(true)
}

func TestCloseProjectInvalidNoteMovesRollback(t *testing.T) {
	e := newTestEnv(t)
	ctx := t.Context()
	user := e.newUser(identidad.RoleMember).ID
	other := e.newUser(identidad.RoleMember).ID
	repo, segs := seededKanban(t, e, user)
	targets, foreign := placeTargets(t, e, user), placeTargets(t, e, other)
	project := targets[reading.PlaceProject]
	mine := projectNote(t, e, user, project)
	archived := projectNote(t, e, user, project)
	if _, err := NewReadingRepository(e.pool).PlaceNote(ctx, user, archived, placeTo(reading.PlaceArchive, targets)); err != nil {
		t.Fatal(err)
	}
	otherNote := projectNote(t, e, other, foreign[reading.PlaceProject])
	elsewhere, err := NewReadingRepository(e.pool).SaveNote(ctx, user, reading.Note{Title: "Suelta"})
	if err != nil {
		t.Fatal(err)
	}
	newAction(t, e, user, "Abierta", e.contextID(t, repo, user, "computer"), segs[0].ID, project)
	state := func() (string, int) {
		t.Helper()
		var status string
		var open int
		if err := e.pool.QueryRow(ctx, `SELECT status, (SELECT count(*) FROM next_actions WHERE project_id=p.id AND NOT done) FROM projects p WHERE id=$1`, project).Scan(&status, &open); err != nil {
			t.Fatal(err)
		}
		return status, open
	}
	status, open := state()
	if open != 1 {
		t.Fatal("acciones abiertas", open)
	}
	before, beforeOther := notesByID(t, e, user), notesByID(t, e, other)

	area, archive := placeTo(reading.PlaceArea, targets), placeTo(reading.PlaceArchive, targets)
	valid := reading.NoteMove{ID: mine, Place: area}
	for name, moves := range map[string][]reading.NoteMove{
		"nota de otra cuenta":   {valid, {ID: otherNote, Place: archive}},
		"nota de otro proyecto": {valid, {ID: elsewhere.ID, Place: archive}},
		"nota archivada":        {valid, {ID: archived, Place: archive}},
		"repetida":              {valid, {ID: mine, Place: archive}},
		"área de otra cuenta":   {{ID: mine, Place: placeTo(reading.PlaceArea, foreign)}},
	} {
		if _, err := repo.UpdateProjectStatus(ctx, user, project, inbox.ProjectCompleted, true, moves); !errors.Is(err, reading.ErrNoteMoves) {
			t.Fatal(name, err)
		}
		if s, o := state(); s != status || o != open {
			t.Fatal(name, s, o)
		}
		if !reflect.DeepEqual(notesByID(t, e, user), before) || !reflect.DeepEqual(notesByID(t, e, other), beforeOther) {
			t.Fatal(name, "las notas cambiaron")
		}
	}
	var openErr kanban.OpenActionsError
	if _, err := repo.UpdateProjectStatus(ctx, user, project, inbox.ProjectCompleted, false, []reading.NoteMove{{ID: otherNote, Place: archive}}); !errors.As(err, &openErr) {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(notesByID(t, e, user), before) {
		t.Fatal("el 409 cambió notas")
	}
}
