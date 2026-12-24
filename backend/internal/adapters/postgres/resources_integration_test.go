//go:build integration

package postgres

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/resource"
)

func TestResourcesCRUD(t *testing.T) {
	e := newTestEnv(t)
	ctx := t.Context()
	user := e.newUser(identidad.RoleMember).ID
	repo := NewResourceRepository(e.pool)
	cocina, err := repo.Save(ctx, user, resource.Resource{Name: "Cocina", Description: "Sartenes\nOllas"})
	if err != nil || cocina.ID == "" || cocina.Archived {
		t.Fatal(cocina, err)
	}
	ropa, err := repo.Save(ctx, user, resource.Resource{Name: "Ropa"})
	if err != nil || ropa.ID == "" {
		t.Fatal(ropa, err)
	}
	if list, err := repo.List(ctx, user); err != nil || !reflect.DeepEqual(list, []resource.Resource{cocina, ropa}) {
		t.Fatal(list, err)
	}
	if err := repo.Archive(ctx, user, cocina.ID); err != nil {
		t.Fatal(err)
	}
	if err := repo.Archive(ctx, user, cocina.ID); err != nil {
		t.Fatal("archivar dos veces debe ser idempotente: ", err)
	}
	// Editar un archivado lo deja archivado, y la respuesta lo dice.
	saved, err := repo.Save(ctx, user, resource.Resource{ID: cocina.ID, Name: "Cocina y horno"})
	if err != nil || !saved.Archived || saved.Name != "Cocina y horno" || saved.Description != "" {
		t.Fatal(saved, err)
	}
	if err := repo.Unarchive(ctx, user, cocina.ID); err != nil {
		t.Fatal(err)
	}
	if err := repo.Unarchive(ctx, user, cocina.ID); err != nil {
		t.Fatal("desarchivar dos veces debe ser idempotente: ", err)
	}
	if list, err := repo.List(ctx, user); err != nil || len(list) != 2 || list[0].Archived || list[0].Name != "Cocina y horno" {
		t.Fatal(list, err)
	}
	if err := repo.Delete(ctx, user, ropa.ID); err != nil {
		t.Fatal(err)
	}
	if err := repo.Delete(ctx, user, ropa.ID); !errors.Is(err, resource.ErrNotFound) {
		t.Fatal(err)
	}
	if err := repo.Archive(ctx, user, ropa.ID); !errors.Is(err, resource.ErrNotFound) {
		t.Fatal(err)
	}
	// Eliminar también sirve para un archivado.
	if err := repo.Archive(ctx, user, cocina.ID); err != nil {
		t.Fatal(err)
	}
	if err := repo.Delete(ctx, user, cocina.ID); err != nil {
		t.Fatal(err)
	}
	if list, err := repo.List(ctx, user); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
}

func TestResourcesIsolation(t *testing.T) {
	e := newTestEnv(t)
	ctx := t.Context()
	user := e.newUser(identidad.RoleMember).ID
	other := e.newUser(identidad.RoleMember).ID
	repo := NewResourceRepository(e.pool)
	active, err := repo.Save(ctx, user, resource.Resource{Name: "Cocina"})
	if err != nil {
		t.Fatal(err)
	}
	archived, err := repo.Save(ctx, user, resource.Resource{Name: "Ropa"})
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Archive(ctx, user, archived.ID); err != nil {
		t.Fatal(err)
	}
	if list, err := repo.List(ctx, other); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
	if _, err := repo.Save(ctx, other, resource.Resource{ID: active.ID, Name: "Ajena"}); !errors.Is(err, resource.ErrNotFound) {
		t.Fatal(err)
	}
	if err := repo.Archive(ctx, other, active.ID); !errors.Is(err, resource.ErrNotFound) {
		t.Fatal(err)
	}
	if err := repo.Unarchive(ctx, other, archived.ID); !errors.Is(err, resource.ErrNotFound) {
		t.Fatal(err)
	}
	if err := repo.Delete(ctx, other, active.ID); !errors.Is(err, resource.ErrNotFound) {
		t.Fatal(err)
	}
	if err := repo.Delete(ctx, other, archived.ID); !errors.Is(err, resource.ErrNotFound) {
		t.Fatal(err)
	}
	want := []resource.Resource{active, {ID: archived.ID, Name: "Ropa", Archived: true}}
	if list, err := repo.List(ctx, user); err != nil || !reflect.DeepEqual(list, want) {
		t.Fatal(list, err)
	}
}

func TestResourcesIdempotentCreate(t *testing.T) {
	e := newTestEnv(t)
	ctx := t.Context()
	store := Creations{Pool: e.pool}
	user := e.newUser(identidad.RoleMember).ID
	other := e.newUser(identidad.RoleMember).ID
	repo := NewResourceRepository(e.pool)
	key := e.newID()
	create := func(owner, name string) func(context.Context) []byte {
		return func(ctx context.Context) []byte {
			saved, err := repo.Save(ctx, owner, resource.Resource{Name: name})
			if err != nil {
				t.Fatal(err)
			}
			return []byte(saved.ID)
		}
	}
	first, conflict, err := store.CreateOnce(ctx, user, key, []byte("pedido"), create(user, "Cocina"))
	if err != nil || conflict || len(first) == 0 {
		t.Fatal(string(first), conflict, err)
	}
	again, conflict, err := store.CreateOnce(ctx, user, key, []byte("pedido"), create(user, "Otra"))
	if err != nil || conflict || string(again) != string(first) {
		t.Fatal(string(again), conflict, err)
	}
	if _, conflict, err := store.CreateOnce(ctx, user, key, []byte("distinto"), create(user, "Tercera")); err != nil || !conflict {
		t.Fatal(conflict, err)
	}
	if list, err := repo.List(ctx, user); err != nil || len(list) != 1 || list[0].Name != "Cocina" {
		t.Fatal(list, err)
	}
	// La clave es por cuenta: otra persona puede usar la misma.
	if got, conflict, err := store.CreateOnce(ctx, other, key, []byte("pedido"), create(other, "Ajena")); err != nil || conflict || len(got) == 0 {
		t.Fatal(string(got), conflict, err)
	}
}

func TestResourcesCheckConstraints(t *testing.T) {
	e := newTestEnv(t)
	ctx := t.Context()
	user := e.newUser(identidad.RoleMember).ID
	insert := func(name, description string) error {
		_, err := e.pool.Exec(ctx, `INSERT INTO resources (user_id,name,description) VALUES ($1,$2,$3)`, user, name, description)
		return err
	}
	for _, tc := range []struct{ name, description string }{
		{"", ""},
		{strings.Repeat("a", 61), ""},
		{"Cocina", strings.Repeat("a", 501)},
	} {
		if err := insert(tc.name, tc.description); err == nil {
			t.Fatal("la base acepta", tc)
		}
	}
	if err := insert(strings.Repeat("á", 60), strings.Repeat("á", 500)); err != nil {
		t.Fatal(err)
	}
}
