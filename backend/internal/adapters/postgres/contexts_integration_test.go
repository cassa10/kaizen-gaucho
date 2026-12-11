//go:build integration

package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
)

// newCustomContext guarda un contexto propio del usuario, con un id nuevo, y lo devuelve.
func newCustomContext(t *testing.T, e *testEnv, repo KanbanRepository, userID, name string) inbox.Context {
	t.Helper()
	id := e.newID()
	c := inbox.Context{ID: id, Code: kanban.CustomContextCode(id), Name: name}
	if err := repo.InsertContext(context.Background(), userID, c); err != nil {
		t.Fatalf("InsertContext: %v", err)
	}
	return c
}

// Renombrar cambia el nombre y deja el código. El id llega en mayúsculas: el repo lo canoniza. Lo ajeno, lo inexistente y un id mal formado responden ErrNotFound (RN-19).
func TestContextsRename(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, _ := seededKanban(t, e, u.ID)
	otherRepo, _ := seededKanban(t, e, other.ID)
	propio := newCustomContext(t, e, repo, u.ID, "Taller")
	ajeno := newCustomContext(t, e, otherRepo, other.ID, "Ajeno")

	if err := repo.RenameContext(ctx, u.ID, strings.ToUpper(propio.ID), "Casa de mamá"); err != nil {
		t.Fatalf("RenameContext: %v", err)
	}
	got, err := repo.FindContext(ctx, u.ID, propio.ID)
	if err != nil {
		t.Fatalf("FindContext: %v", err)
	}
	if got.Name != "Casa de mamá" || got.Code != propio.Code {
		t.Fatalf("contexto = %+v, want nombre Casa de mamá y código %s", got, propio.Code)
	}

	for _, id := range []string{ajeno.ID, "no-es-uuid", e.newID()} {
		if err := repo.RenameContext(ctx, u.ID, id, "Robado"); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("RenameContext(%s) err = %v, want ErrNotFound", id, err)
		}
	}
	if got, err := otherRepo.FindContext(ctx, other.ID, ajeno.ID); err != nil || got.Name != "Ajeno" {
		t.Fatalf("contexto ajeno = %+v, %v; want sin cambios", got, err)
	}
}

// Una Acción Siguiente que usa el contexto no impide renombrarlo (RN-42), pero sí borrarlo: el borrado responde ErrContextInUse y el contexto queda con el nombre nuevo.
func TestContextsInUseAllowsRenameBlocksDelete(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	propio := newCustomContext(t, e, repo, u.ID, "Taller")
	newAction(t, e, u.ID, "Cambiar la canilla", propio.ID, segs[0].ID, nil)

	if err := repo.RenameContext(ctx, u.ID, propio.ID, "Casa"); err != nil {
		t.Fatalf("renombrar en uso: %v", err)
	}
	if err := repo.DeleteContext(ctx, u.ID, propio.ID); !errors.Is(err, kanban.ErrContextInUse) {
		t.Fatalf("borrar en uso err = %v, want ErrContextInUse", err)
	}
	if got, err := repo.FindContext(ctx, u.ID, propio.ID); err != nil || got.Name != "Casa" || got.Code != propio.Code {
		t.Fatalf("contexto = %+v, %v; want nombre Casa y código %s", got, err, propio.Code)
	}
}

// Borrar un contexto sin acciones lo quita. Lo ajeno, lo inexistente y un id mal formado responden ErrNotFound (RN-19) y no tocan nada.
func TestContextsDelete(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, _ := seededKanban(t, e, u.ID)
	otherRepo, _ := seededKanban(t, e, other.ID)
	propio := newCustomContext(t, e, repo, u.ID, "Taller")
	ajeno := newCustomContext(t, e, otherRepo, other.ID, "Ajeno")

	for _, id := range []string{ajeno.ID, "no-es-uuid", e.newID()} {
		if err := repo.DeleteContext(ctx, u.ID, id); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("DeleteContext(%s) err = %v, want ErrNotFound", id, err)
		}
	}
	if err := repo.DeleteContext(ctx, u.ID, strings.ToUpper(propio.ID)); err != nil {
		t.Fatalf("DeleteContext: %v", err)
	}
	if _, err := repo.FindContext(ctx, u.ID, propio.ID); !errors.Is(err, inbox.ErrNotFound) {
		t.Fatalf("contexto borrado: FindContext err = %v, want ErrNotFound", err)
	}
	if _, err := otherRepo.FindContext(ctx, other.ID, ajeno.ID); err != nil {
		t.Fatalf("contexto ajeno: FindContext: %v", err)
	}
}

// Un predefinido no se toca desde el repo, ni con una acción que lo use: renombrar o borrar responde kanban.ErrSystemContext y la fila queda igual (RN-42).
func TestContextsSystemRowsAreNotTouched(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	rockID := e.contextID(t, repo, u.ID, "rock")
	newAction(t, e, u.ID, "Llamar al banco", rockID, segs[0].ID, nil)

	if err := repo.RenameContext(ctx, u.ID, rockID, "Casa"); !errors.Is(err, kanban.ErrSystemContext) {
		t.Fatalf("renombrar predefinido err = %v, want ErrSystemContext", err)
	}
	if err := repo.DeleteContext(ctx, u.ID, rockID); !errors.Is(err, kanban.ErrSystemContext) {
		t.Fatalf("borrar predefinido err = %v, want ErrSystemContext", err)
	}
	if got, err := repo.FindContext(ctx, u.ID, rockID); err != nil || got.Name != "Roca" || !got.IsSystem {
		t.Fatalf("predefinido = %+v, %v; want Roca sin cambios", got, err)
	}
}
