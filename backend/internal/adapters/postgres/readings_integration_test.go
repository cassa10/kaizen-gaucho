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
	want := reading.Note{ID: old.ID, Title: "Vieja", URL: "https://a.com", Author: "Ana", Comment: "uno\ndos", Rating: &rating}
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
	edit.Rating = &rating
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
