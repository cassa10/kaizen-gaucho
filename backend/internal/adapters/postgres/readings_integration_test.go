//go:build integration

package postgres

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/ids"
)

func TestReadingsCRUD(t *testing.T) {
	e := newTestEnv(t)
	ctx := t.Context()
	user := e.newUser(identidad.RoleMember).ID
	repo := NewReadingRepository(e.pool)
	first, err := repo.Save(ctx, user, reading.Reading{Title: "Primera", URL: "HTTPS://a.com", Author: "Ana"})
	if err != nil || first.ID == "" || first.Status != reading.StatusUnread || first.Rating != nil {
		t.Fatal(first, err)
	}
	second, err := repo.Save(ctx, user, reading.Reading{Title: "Segunda"})
	if err != nil {
		t.Fatal(err)
	}
	if list, err := repo.List(ctx, user); err != nil || !reflect.DeepEqual(list, []reading.Reading{second, first}) {
		t.Fatal(list, err)
	}
	rating := 5
	first.Title, first.URL, first.Author = "Primera bis", "", ""
	first.Status, first.Rating = reading.StatusRead, &rating
	if saved, err := repo.Save(ctx, user, first); err != nil || !reflect.DeepEqual(saved, first) {
		t.Fatal(saved, err)
	}
	if list, err := repo.List(ctx, user); err != nil || !reflect.DeepEqual(list, []reading.Reading{second, first}) {
		t.Fatal(list, err)
	}
	first.Rating = nil
	if saved, err := repo.Save(ctx, user, first); err != nil || saved.Rating != nil {
		t.Fatal(saved, err)
	}
	if list, err := repo.List(ctx, user); err != nil || !reflect.DeepEqual(list, []reading.Reading{second, first}) {
		t.Fatal(list, err)
	}
	if err := repo.Delete(ctx, user, first.ID); err != nil {
		t.Fatal(err)
	}
	if err := repo.Delete(ctx, user, first.ID); !errors.Is(err, reading.ErrNotFound) {
		t.Fatal(err)
	}
}

func TestReadingsIsolation(t *testing.T) {
	e := newTestEnv(t)
	ctx := t.Context()
	user := e.newUser(identidad.RoleMember).ID
	other := e.newUser(identidad.RoleMember).ID
	repo := NewReadingRepository(e.pool)
	mine, err := repo.Save(ctx, user, reading.Reading{Title: "Mía"})
	if err != nil {
		t.Fatal(err)
	}
	if list, err := repo.List(ctx, other); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
	foreign := mine
	foreign.Title = "Ajena"
	if _, err := repo.Save(ctx, other, foreign); !errors.Is(err, reading.ErrNotFound) {
		t.Fatal(err)
	}
	if err := repo.Delete(ctx, other, mine.ID); !errors.Is(err, reading.ErrNotFound) {
		t.Fatal(err)
	}
	if list, err := repo.List(ctx, user); err != nil || !reflect.DeepEqual(list, []reading.Reading{mine}) {
		t.Fatal(list, err)
	}
}

func TestReadingsIdempotentCreate(t *testing.T) {
	e := newTestEnv(t)
	ctx := t.Context()
	store := Creations{Pool: e.pool}
	user := e.newUser(identidad.RoleMember).ID
	repo := NewReadingRepository(e.pool)
	key := e.newID()
	create := func(ctx context.Context) []byte {
		saved, err := repo.Save(ctx, user, reading.Reading{Title: "Nota"})
		if err != nil {
			t.Fatal(err)
		}
		return []byte(saved.ID)
	}
	first, conflict, err := store.CreateOnce(ctx, user, key, []byte("pedido"), create)
	if err != nil || conflict || len(first) == 0 {
		t.Fatal(string(first), conflict, err)
	}
	again, conflict, err := store.CreateOnce(ctx, user, key, []byte("pedido"), create)
	if err != nil || conflict || string(again) != string(first) {
		t.Fatal(string(again), conflict, err)
	}
	if list, err := repo.List(ctx, user); err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
}

func TestReadingsCheckConstraints(t *testing.T) {
	e := newTestEnv(t)
	ctx := t.Context()
	user := e.newUser(identidad.RoleMember).ID
	type row struct {
		title, url, author, status string
		rating                     int
	}
	insert := func(r row) error {
		_, err := e.pool.Exec(ctx, `INSERT INTO saved_items (user_id,title,url,author,status,rating) VALUES ($1,$2,$3,$4,$5,$6)`, user, r.title, r.url, r.author, r.status, r.rating)
		return err
	}
	ok := row{strings.Repeat("á", 200), "http://a.com", strings.Repeat("á", 100), "read", 5}
	if err := insert(ok); err != nil {
		t.Fatal(err)
	}
	for _, edit := range []func(*row){
		func(r *row) { r.title = " " },
		func(r *row) { r.title = strings.Repeat("a", 201) },
		func(r *row) { r.url = "javascript:alert(1)" },
		func(r *row) { r.url = "https://a.com/" + strings.Repeat("a", 2048) },
		func(r *row) { r.author = strings.Repeat("a", 101) },
		func(r *row) { r.status = "otro" },
		func(r *row) { r.rating = 0 },
		func(r *row) { r.rating = 6 },
	} {
		bad := ok
		edit(&bad)
		requireSQLState(t, insert(bad), "23514")
	}
}

func TestNotesAndConversion(t *testing.T) {
	e := newTestEnv(t)
	ctx := t.Context()
	user := e.newUser(identidad.RoleMember).ID
	repo := NewReadingRepository(e.pool)
	old, err := repo.Save(ctx, user, reading.Reading{Title: "Vieja", URL: "https://a.com", Author: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	rating := 4
	old.Status, old.Rating = reading.StatusReading, &rating
	if _, err := repo.Save(ctx, user, old); err != nil {
		t.Fatal(err)
	}
	created, err := repo.SaveNote(ctx, user, reading.Note{Title: "Creada"})
	if err != nil || created.ID == "" || created.Comment != "" || created.Rating != nil {
		t.Fatal(created, err)
	}
	if list, err := repo.List(ctx, user); err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}

	converted, err := repo.Convert(ctx, user, old.ID, "uno\ndos")
	unfiled := reading.Place{Type: reading.PlaceUnfiled}
	want := reading.Note{ID: old.ID, Title: "Vieja", URL: "https://a.com", Author: "Ana", Comment: "uno\ndos", Rating: &rating, Place: unfiled}
	if err != nil || !reflect.DeepEqual(converted, want) {
		t.Fatal(converted, err)
	}
	if list, err := repo.List(ctx, user); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
	if list, err := repo.ListNotes(ctx, user); err != nil || !reflect.DeepEqual(list, []reading.Note{converted, created}) {
		t.Fatal(list, err)
	}
	var rows int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM saved_items WHERE user_id=$1`, user).Scan(&rows); err != nil || rows != 2 {
		t.Fatal(rows, err)
	}
	if _, err := repo.Convert(ctx, user, old.ID, "otra"); !errors.Is(err, reading.ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := repo.Save(ctx, user, old); !errors.Is(err, reading.ErrNotFound) {
		t.Fatal(err)
	}
	if err := repo.Delete(ctx, user, old.ID); !errors.Is(err, reading.ErrNotFound) {
		t.Fatal(err)
	}

	edit := reading.Note{ID: old.ID, Title: "Editada"}
	saved, err := repo.SaveNote(ctx, user, edit)
	edit.Rating, edit.Place = &rating, unfiled
	if err != nil || !reflect.DeepEqual(saved, edit) {
		t.Fatal(saved, err)
	}
	if list, err := repo.ListNotes(ctx, user); err != nil || !reflect.DeepEqual(list, []reading.Note{edit, created}) {
		t.Fatal(list, err)
	}

	unread, err := repo.Save(ctx, user, reading.Reading{Title: "Lectura"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.SaveNote(ctx, user, reading.Note{ID: unread.ID, Title: "x"}); !errors.Is(err, reading.ErrNoteNotFound) {
		t.Fatal(err)
	}
	if err := repo.DeleteNote(ctx, user, unread.ID); !errors.Is(err, reading.ErrNoteNotFound) {
		t.Fatal(err)
	}
	if err := repo.DeleteNote(ctx, user, old.ID); err != nil {
		t.Fatal(err)
	}
	if err := repo.DeleteNote(ctx, user, old.ID); !errors.Is(err, reading.ErrNoteNotFound) {
		t.Fatal(err)
	}
	_, err = e.pool.Exec(ctx, `UPDATE saved_items SET comment=$2 WHERE id=$1`, created.ID, strings.Repeat("a", 501))
	requireSQLState(t, err, "23514")
}

func TestNotesIsolation(t *testing.T) {
	e := newTestEnv(t)
	ctx := t.Context()
	user := e.newUser(identidad.RoleMember).ID
	other := e.newUser(identidad.RoleMember).ID
	repo := NewReadingRepository(e.pool)
	mine, err := repo.SaveNote(ctx, user, reading.Note{Title: "Mía"})
	if err != nil {
		t.Fatal(err)
	}
	pending, err := repo.Save(ctx, user, reading.Reading{Title: "Lectura"})
	if err != nil {
		t.Fatal(err)
	}
	if list, err := repo.ListNotes(ctx, other); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
	if _, err := repo.SaveNote(ctx, other, reading.Note{ID: mine.ID, Title: "Ajena"}); !errors.Is(err, reading.ErrNoteNotFound) {
		t.Fatal(err)
	}
	if err := repo.DeleteNote(ctx, other, mine.ID); !errors.Is(err, reading.ErrNoteNotFound) {
		t.Fatal(err)
	}
	if _, err := repo.Convert(ctx, other, pending.ID, ""); !errors.Is(err, reading.ErrNotFound) {
		t.Fatal(err)
	}
	if list, err := repo.ListNotes(ctx, user); err != nil || !reflect.DeepEqual(list, []reading.Note{mine}) {
		t.Fatal(list, err)
	}
	if list, err := repo.List(ctx, user); err != nil || !reflect.DeepEqual(list, []reading.Reading{pending}) {
		t.Fatal(list, err)
	}
}

// placeTargets crea un proyecto, un área y un recurso de la cuenta.
func placeTargets(t *testing.T, e *testEnv, user string) map[reading.PlaceType]string {
	t.Helper()
	ids := map[reading.PlaceType]string{}
	for kind, query := range map[reading.PlaceType]string{
		reading.PlaceProject:  `WITH s AS (INSERT INTO segments (id,user_id,name) VALUES (uuidv7(),$1,'Lugar') RETURNING id) INSERT INTO projects (id,user_id,segment_id,title) SELECT uuidv7(),$1,id,'Proyecto' FROM s RETURNING id`,
		reading.PlaceArea:     `INSERT INTO areas (user_id,name,color,emoji) VALUES ($1,'Área','red','🏠') RETURNING id`,
		reading.PlaceResource: `INSERT INTO resources (user_id,name) VALUES ($1,'Recurso') RETURNING id`,
	} {
		var id string
		if err := e.pool.QueryRow(t.Context(), query, user).Scan(&id); err != nil {
			t.Fatal(kind, err)
		}
		ids[kind] = id
	}
	return ids
}

func placeTo(kind reading.PlaceType, targets map[reading.PlaceType]string) reading.Place {
	p := reading.Place{Type: kind}
	if id, ok := targets[kind]; ok {
		p.ID = &id
	}
	return p
}

func requirePlace(t *testing.T, n reading.Note, err error, kind reading.PlaceType, id, name string) {
	t.Helper()
	deref := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	if err != nil || n.Place.Type != kind || deref(n.Place.ID) != id || deref(n.Place.Name) != name {
		t.Fatal(n.Place.Type, deref(n.Place.ID), deref(n.Place.Name), err)
	}
}

func TestNotePlaces(t *testing.T) {
	e := newTestEnv(t)
	ctx := t.Context()
	user := e.newUser(identidad.RoleMember).ID
	repo := NewReadingRepository(e.pool)
	targets := placeTargets(t, e, user)
	note, err := repo.SaveNote(ctx, user, reading.Note{Title: "Nota"})
	requirePlace(t, note, err, reading.PlaceUnfiled, "", "")

	names := map[reading.PlaceType]string{reading.PlaceProject: "Proyecto", reading.PlaceArea: "Área", reading.PlaceResource: "Recurso"}
	for _, kind := range []reading.PlaceType{reading.PlaceProject, reading.PlaceArea, reading.PlaceResource} {
		for range 2 { // repetir no cambia nada
			got, err := repo.PlaceNote(ctx, user, note.ID, placeTo(kind, targets))
			requirePlace(t, got, err, kind, targets[kind], names[kind])
		}
		edited, err := repo.SaveNote(ctx, user, reading.Note{ID: note.ID, Title: "Editada"})
		requirePlace(t, edited, err, kind, targets[kind], names[kind])
		for range 2 { // archivar y volver a archivar conservan el origen
			got, err := repo.PlaceNote(ctx, user, note.ID, placeTo(reading.PlaceArchive, targets))
			requirePlace(t, got, err, reading.PlaceArchive, targets[kind], names[kind])
		}
		list, err := repo.ListNotes(ctx, user)
		if err != nil || len(list) != 1 {
			t.Fatal(list, err)
		}
		requirePlace(t, list[0], nil, reading.PlaceArchive, targets[kind], names[kind])
	}
	got, err := repo.PlaceNote(ctx, user, note.ID, placeTo(reading.PlaceUnfiled, targets))
	requirePlace(t, got, err, reading.PlaceUnfiled, "", "")
	got, err = repo.PlaceNote(ctx, user, note.ID, placeTo(reading.PlaceArchive, targets))
	requirePlace(t, got, err, reading.PlaceArchive, "", "")

	if _, err := e.pool.Exec(ctx, `UPDATE resources SET name='Cocina' WHERE id=$1`, targets[reading.PlaceResource]); err != nil {
		t.Fatal(err)
	}
	got, err = repo.PlaceNote(ctx, user, note.ID, placeTo(reading.PlaceResource, targets))
	requirePlace(t, got, err, reading.PlaceResource, targets[reading.PlaceResource], "Cocina")

	_, err = e.pool.Exec(ctx, `UPDATE saved_items SET area_id=$2 WHERE id=$1`, note.ID, targets[reading.PlaceArea])
	requireSQLState(t, err, "23514")

	pending, err := repo.Save(ctx, user, reading.Reading{Title: "Lectura"})
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []reading.PlaceType{reading.PlaceArchive, reading.PlaceProject} {
		if _, err := repo.PlaceNote(ctx, user, pending.ID, placeTo(kind, targets)); !errors.Is(err, reading.ErrNoteNotFound) {
			t.Fatal(err)
		}
	}
	_, err = e.pool.Exec(ctx, `UPDATE saved_items SET archived=true WHERE id=$1`, pending.ID)
	requireSQLState(t, err, "23514")
	converted, err := repo.Convert(ctx, user, pending.ID, "")
	requirePlace(t, converted, err, reading.PlaceUnfiled, "", "")
}

func TestNotePlacesIsolation(t *testing.T) {
	e := newTestEnv(t)
	ctx := t.Context()
	user := e.newUser(identidad.RoleMember).ID
	other := e.newUser(identidad.RoleMember).ID
	repo := NewReadingRepository(e.pool)
	mine := placeTargets(t, e, user)
	foreign := placeTargets(t, e, other)
	note, err := repo.SaveNote(ctx, user, reading.Note{Title: "Mía"})
	if err != nil {
		t.Fatal(err)
	}
	missing := e.newID()
	for _, kind := range []reading.PlaceType{reading.PlaceProject, reading.PlaceArea, reading.PlaceResource} {
		for _, target := range []string{foreign[kind], missing} {
			if _, err := repo.PlaceNote(ctx, user, note.ID, reading.Place{Type: kind, ID: &target}); !errors.Is(err, reading.ErrPlaceID) {
				t.Fatal(kind, err)
			}
		}
		// La nota ajena o inexistente gana sobre el destino inválido.
		for _, p := range []reading.Place{placeTo(kind, foreign), placeTo(kind, mine), {Type: kind, ID: &missing}} {
			if _, err := repo.PlaceNote(ctx, other, note.ID, p); !errors.Is(err, reading.ErrNoteNotFound) {
				t.Fatal(kind, err)
			}
		}
	}
	list, err := repo.ListNotes(ctx, user)
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	requirePlace(t, list[0], nil, reading.PlaceUnfiled, "", "")
}

func TestNotePlaceTargetDeleted(t *testing.T) {
	e := newTestEnv(t)
	ctx := t.Context()
	user := e.newUser(identidad.RoleMember).ID
	repo := NewReadingRepository(e.pool)
	targets := placeTargets(t, e, user)
	for kind, remove := range map[reading.PlaceType]func(context.Context, string, string) error{
		reading.PlaceProject:  NewKanbanRepository(e.pool, ids.Generator{}).DeleteProject,
		reading.PlaceArea:     NewAreaRepository(e.pool).Delete,
		reading.PlaceResource: NewResourceRepository(e.pool).Delete,
	} {
		var notes []string
		for _, archive := range []bool{false, true} {
			note, err := repo.SaveNote(ctx, user, reading.Note{Title: string(kind)})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := repo.PlaceNote(ctx, user, note.ID, placeTo(kind, targets)); err != nil {
				t.Fatal(err)
			}
			if archive {
				if _, err := repo.PlaceNote(ctx, user, note.ID, placeTo(reading.PlaceArchive, targets)); err != nil {
					t.Fatal(err)
				}
			}
			notes = append(notes, note.ID)
		}
		if err := remove(ctx, user, targets[kind]); err != nil {
			t.Fatal(kind, err)
		}
		list, err := repo.ListNotes(ctx, user)
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for _, n := range list {
			switch n.ID {
			case notes[0]:
				requirePlace(t, n, nil, reading.PlaceUnfiled, "", "")
				found++
			case notes[1]:
				requirePlace(t, n, nil, reading.PlaceArchive, "", "")
				found++
			}
		}
		if found != 2 {
			t.Fatal(kind, list)
		}
	}
}
