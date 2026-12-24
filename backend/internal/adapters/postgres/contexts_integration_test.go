//go:build integration

package postgres

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
)

// newCustomContext guarda un contexto propio del usuario, con un id nuevo y el color por defecto, y lo devuelve.
func newCustomContext(t *testing.T, e *testEnv, repo KanbanRepository, userID, name string) inbox.Context {
	t.Helper()
	id := e.newID()
	c := inbox.Context{ID: id, Code: kanban.CustomContextCode(id), Name: name, Color: inbox.ColorStone}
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

	if err := repo.UpdateContext(ctx, u.ID, strings.ToUpper(propio.ID), ptr("Casa de mamá"), nil); err != nil {
		t.Fatalf("UpdateContext: %v", err)
	}
	got, err := repo.FindContext(ctx, u.ID, propio.ID)
	if err != nil {
		t.Fatalf("FindContext: %v", err)
	}
	if got.Name != "Casa de mamá" || got.Code != propio.Code {
		t.Fatalf("contexto = %+v, want nombre Casa de mamá y código %s", got, propio.Code)
	}

	for _, id := range []string{ajeno.ID, "no-es-uuid", e.newID()} {
		if err := repo.UpdateContext(ctx, u.ID, id, ptr("Robado"), nil); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("UpdateContext(%s) err = %v, want ErrNotFound", id, err)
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

	if err := repo.UpdateContext(ctx, u.ID, propio.ID, ptr("Casa"), nil); err != nil {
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

	if err := repo.UpdateContext(ctx, u.ID, rockID, ptr("Casa"), nil); !errors.Is(err, kanban.ErrSystemContext) {
		t.Fatalf("renombrar predefinido err = %v, want ErrSystemContext", err)
	}
	if err := repo.DeleteContext(ctx, u.ID, rockID); !errors.Is(err, kanban.ErrSystemContext) {
		t.Fatalf("borrar predefinido err = %v, want ErrSystemContext", err)
	}
	if got, err := repo.FindContext(ctx, u.ID, rockID); err != nil || got.Name != "Roca" || !got.IsSystem {
		t.Fatalf("predefinido = %+v, %v; want Roca sin cambios", got, err)
	}
}

// Cada predefinido se siembra con su color (RN-51) y un contexto propio nuevo queda en stone. ListContexts y FindContext lo devuelven.
func TestContextsColorDefaults(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, _ := seededKanban(t, e, u.ID)
	list, err := repo.ListContexts(ctx, u.ID)
	if err != nil {
		t.Fatalf("ListContexts: %v", err)
	}
	byCode := map[string]inbox.Context{}
	for _, c := range list {
		byCode[c.Code] = c
	}
	for _, seed := range inbox.DefaultContexts {
		if got := byCode[seed.Code].Color; got != seed.Color {
			t.Fatalf("%s: color = %q, want %q", seed.Code, got, seed.Color)
		}
	}
	propio := newCustomContext(t, e, repo, u.ID, "Taller")
	if got, err := repo.FindContext(ctx, u.ID, propio.ID); err != nil || got.Color != inbox.ColorStone {
		t.Fatalf("contexto propio = %+v, %v; want stone", got, err)
	}
}

// El color se cambia en un predefinido y en uno propio, sin tocar el nombre ni el código (RN-42, RN-51).
func TestContextsUpdateColor(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, _ := seededKanban(t, e, u.ID)
	propio := newCustomContext(t, e, repo, u.ID, "Taller")
	rockID := e.contextID(t, repo, u.ID, "rock")
	violet, celeste := inbox.ColorViolet, inbox.ColorCeleste

	if err := repo.UpdateContext(ctx, u.ID, rockID, nil, &violet); err != nil {
		t.Fatalf("color en predefinido: %v", err)
	}
	if err := repo.UpdateContext(ctx, u.ID, strings.ToUpper(propio.ID), nil, &celeste); err != nil {
		t.Fatalf("color en propio: %v", err)
	}
	if got, err := repo.FindContext(ctx, u.ID, rockID); err != nil || got.Color != inbox.ColorViolet || got.Name != "Roca" || !got.IsSystem {
		t.Fatalf("predefinido = %+v, %v; want Roca con violet", got, err)
	}
	if got, err := repo.FindContext(ctx, u.ID, propio.ID); err != nil || got.Color != inbox.ColorCeleste || got.Name != "Taller" || got.Code != propio.Code {
		t.Fatalf("propio = %+v, %v; want Taller con celeste y código %s", got, err, propio.Code)
	}
	list, err := repo.ListContexts(ctx, u.ID)
	if err != nil {
		t.Fatalf("ListContexts: %v", err)
	}
	if i := slices.IndexFunc(list, func(c inbox.Context) bool { return c.Code == "rock" }); i < 0 || list[i].Color != inbox.ColorViolet {
		t.Fatalf("ListContexts no devuelve el color nuevo: %+v", list)
	}
}

// Un predefinido con nombre no cambia ni con un color en la misma operación: la fila queda como estaba (RN-42).
func TestContextsSystemNameWithColorChangesNothing(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, _ := seededKanban(t, e, u.ID)
	rockID := e.contextID(t, repo, u.ID, "rock")
	violet := inbox.ColorViolet

	if err := repo.UpdateContext(ctx, u.ID, rockID, ptr("Casa"), &violet); !errors.Is(err, kanban.ErrSystemContext) {
		t.Fatalf("err = %v, want ErrSystemContext", err)
	}
	if got, err := repo.FindContext(ctx, u.ID, rockID); err != nil || got.Name != "Roca" || got.Color != inbox.ColorRed {
		t.Fatalf("predefinido = %+v, %v; want Roca y red sin cambios", got, err)
	}
}

// Lo ajeno, lo inexistente y un id mal formado responden ErrNotFound al cambiar el color, también un predefinido de otro usuario (RN-19).
func TestContextsColorIsolation(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	repo, _ := seededKanban(t, e, u.ID)
	otherRepo, _ := seededKanban(t, e, other.ID)
	ajeno := newCustomContext(t, e, otherRepo, other.ID, "Ajeno")
	ajenoRockID := e.contextID(t, otherRepo, other.ID, "rock")
	violet := inbox.ColorViolet

	for _, id := range []string{ajeno.ID, ajenoRockID, "no-es-uuid", e.newID()} {
		if err := repo.UpdateContext(ctx, u.ID, id, nil, &violet); !errors.Is(err, kanban.ErrNotFound) {
			t.Fatalf("UpdateContext(%s) err = %v, want ErrNotFound", id, err)
		}
	}
	if got, err := otherRepo.FindContext(ctx, other.ID, ajeno.ID); err != nil || got.Color != inbox.ColorStone {
		t.Fatalf("contexto ajeno = %+v, %v; want stone sin cambios", got, err)
	}
	if got, err := otherRepo.FindContext(ctx, other.ID, ajenoRockID); err != nil || got.Color != inbox.ColorRed {
		t.Fatalf("predefinido ajeno = %+v, %v; want red sin cambios", got, err)
	}
}

// El CHECK de la base rechaza una clave fuera de la paleta, aunque no pase por el servicio (RN-51).
func TestContextsColorCheckConstraint(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, _ := seededKanban(t, e, u.ID)
	propio := newCustomContext(t, e, repo, u.ID, "Taller")

	_, err := e.pool.Exec(ctx, `UPDATE contexts SET color = 'pink' WHERE id = $1`, propio.ID)
	requireSQLState(t, err, "23514")
}

// El trigger de la base protege los predefinidos aunque no se pase por el repo: ni DELETE ni cambio de code o is_system. El color sí cambia y borrar la cuenta se lleva todos sus contextos (RN-42, RN-51).
func TestContextsSystemProtectedByDatabase(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, _ := seededKanban(t, e, u.ID)
	rockID := e.contextID(t, repo, u.ID, "rock")
	propio := newCustomContext(t, e, repo, u.ID, "Taller")

	for _, q := range []string{
		`DELETE FROM contexts WHERE id = $1`,
		`UPDATE contexts SET is_system = false WHERE id = $1`,
		`UPDATE contexts SET code = 'otro' WHERE id = $1`,
	} {
		_, err := e.pool.Exec(ctx, q, rockID)
		requireSQLState(t, err, "23001")
	}
	if _, err := e.pool.Exec(ctx, `UPDATE contexts SET color = 'green' WHERE id = $1`, rockID); err != nil {
		t.Fatalf("cambiar color: %v", err)
	}
	if _, err := e.pool.Exec(ctx, `DELETE FROM contexts WHERE id = $1`, propio.ID); err != nil {
		t.Fatalf("borrar contexto propio: %v", err)
	}

	e.deleteUser(u.ID)
	var n int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM contexts WHERE user_id = $1`, u.ID).Scan(&n); err != nil {
		t.Fatalf("contar contextos: %v", err)
	}
	if n != 0 {
		t.Fatalf("quedaron %d contextos tras borrar la cuenta", n)
	}
}
