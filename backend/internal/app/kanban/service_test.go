package kanban

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/dailyplan"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/kanban"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/reading"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/clock"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

func TestBoardGroupsOpenActionsByContext(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	groups, err := svc.Board(context.Background(), userA, kanban.Filter{})
	if err != nil {
		t.Fatalf("Board: %v", err)
	}
	// Una columna por contexto del usuario, en orden. act-2 está hecha y act-ajena es de otro usuario.
	if len(groups) != 2 || groups[0].Context.ID != "ctx-rock" || groups[1].Context.ID != "ctx-compu" {
		t.Fatalf("groups = %+v, want Roca y Compu en orden", groups)
	}
	if len(groups[0].Actions) != 0 {
		t.Fatalf("Roca = %+v, want sin acciones abiertas", groups[0].Actions)
	}
	if len(groups[1].Actions) != 1 || groups[1].Actions[0].ID != "act-1" {
		t.Fatalf("Compu = %+v, want solo act-1", groups[1].Actions)
	}
	if f.seeded != 1 {
		t.Fatalf("seeded = %d, want 1", f.seeded)
	}
}

func TestBoardPassesFilterToRepo(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	seg := "seg-trabajo"
	if _, err := svc.Board(context.Background(), userA, kanban.Filter{SegmentID: &seg, ShowPaused: true}); err != nil {
		t.Fatalf("Board: %v", err)
	}
	if f.gotFilter.SegmentID == nil || *f.gotFilter.SegmentID != seg || f.gotFilter.ProjectID != nil || !f.gotFilter.ShowPaused {
		t.Fatalf("filtro recibido = %+v, want segmento %q y ShowPaused", f.gotFilter, seg)
	}
}

func TestBoardErrors(t *testing.T) {
	t.Parallel()
	for _, op := range []string{"EnsureDefaults", "ListContexts", "CheckFilter", "OpenActions"} {
		t.Run(op, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			f.fail[op] = errBoom
			svc, _ := newService(f)
			if _, err := svc.Board(context.Background(), userA, kanban.Filter{}); !errors.Is(err, errBoom) {
				t.Fatalf("err = %v, want errBoom", err)
			}
		})
	}
}

// Un filtro que no es del usuario responde kanban.ErrNotFound (RN-19) antes de listar acciones.
func TestBoardRejectsFilterBeforeListingActions(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.fail["CheckFilter"] = kanban.ErrNotFound
	svc, _ := newService(f)
	seg := "seg-ajeno"
	_, err := svc.Board(context.Background(), userA, kanban.Filter{SegmentID: &seg})
	if !errors.Is(err, kanban.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if f.checked.SegmentID == nil || *f.checked.SegmentID != seg {
		t.Fatalf("CheckFilter recibió %+v, want segmento %q", f.checked, seg)
	}
	if f.opened != 0 {
		t.Fatalf("OpenActions se llamó %d veces, want 0", f.opened)
	}
}

// Los filtros se guardan por usuario: el ajeno no ve los de A (RN-19).
func TestFiltersAreSavedPerUser(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	ctx := context.Background()
	seg, proj := "seg-trabajo", "proj-1"
	if err := svc.SaveFilters(ctx, userA, kanban.Filter{SegmentID: &seg, ProjectID: &proj, ShowPaused: true}); err != nil {
		t.Fatalf("SaveFilters: %v", err)
	}
	got, err := svc.Filters(ctx, userA)
	if err != nil || got.SegmentID == nil || *got.SegmentID != seg || got.ProjectID == nil || *got.ProjectID != proj || !got.ShowPaused {
		t.Fatalf("Filters = %+v, %v; want los guardados", got, err)
	}
	other, err := svc.Filters(ctx, userB)
	if err != nil || other.SegmentID != nil || other.ProjectID != nil || other.ShowPaused {
		t.Fatalf("Filters de otro usuario = %+v, %v; want vacío", other, err)
	}
}

func TestFiltersErrors(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.fail["SaveFilters"] = errBoom
	svc, _ := newService(f)
	if err := svc.SaveFilters(context.Background(), userA, kanban.Filter{}); !errors.Is(err, errBoom) {
		t.Fatalf("SaveFilters err = %v, want errBoom", err)
	}
	f = fixture()
	f.fail["Filters"] = errBoom
	svc, _ = newService(f)
	if _, err := svc.Filters(context.Background(), userA); !errors.Is(err, errBoom) {
		t.Fatalf("Filters err = %v, want errBoom", err)
	}
}

func TestMoveActionMovesOpenActionToOwnContext(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	if err := svc.moveAction(context.Background(), userA, "act-1", "ctx-rock", nil, nil); err != nil {
		t.Fatalf("MoveAction: %v", err)
	}
	if len(f.moves) != 1 || f.moves[0] != (move{userID: userA, actionID: "act-1", contextID: "ctx-rock"}) {
		t.Fatalf("moves = %+v", f.moves)
	}
}

// Acción o contexto inexistente o ajeno responde 404; la acción hecha responde 409. 404 gana: se verifican los dos recursos antes de mirar si está hecha.
func TestMoveActionRejectsWithoutWriting(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		actionID string
		ctxID    string
		wantErr  error
	}{
		{name: "acción ajena responde no encontrado (RN-19)", actionID: "act-ajena", ctxID: "ctx-rock", wantErr: kanban.ErrNotFound},
		{name: "acción inexistente", actionID: "nope", ctxID: "ctx-rock", wantErr: kanban.ErrNotFound},
		{name: "contexto ajeno", actionID: "act-1", ctxID: "ctx-ajeno", wantErr: kanban.ErrNotFound},
		{name: "contexto inexistente", actionID: "act-1", ctxID: "nope", wantErr: kanban.ErrNotFound},
		{name: "acción hecha (409)", actionID: "act-2", ctxID: "ctx-compu", wantErr: kanban.ErrAlreadyDone},
		{name: "hecha y contexto ajeno: 404", actionID: "act-2", ctxID: "ctx-ajeno", wantErr: kanban.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, _ := newService(f)
			if err := svc.moveAction(context.Background(), userA, tt.actionID, tt.ctxID, nil, nil); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(f.moves) != 0 {
				t.Fatalf("movió aunque falló: %+v", f.moves)
			}
		})
	}
}

func TestMoveActionErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		op      string
		err     error
		wantErr error
	}{
		{name: "buscar acción falla", op: "FindAction", err: errBoom, wantErr: errBoom},
		{name: "buscar contexto falla", op: "FindContext", err: errBoom, wantErr: errBoom},
		{name: "mover falla", op: "MoveAction", err: errBoom, wantErr: errBoom},
		// Carrera: la acción se marca hecha entre la lectura y la escritura.
		{name: "carrera: el repo informa hecha", op: "MoveAction", err: kanban.ErrAlreadyDone, wantErr: kanban.ErrAlreadyDone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			f.fail[tt.op] = tt.err
			svc, _ := newService(f)
			if err := svc.moveAction(context.Background(), userA, "act-1", "ctx-rock", nil, nil); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func elevenIDs() []string {
	ids := make([]string, 11)
	for i := range ids {
		ids[i] = fmt.Sprintf("act-%d", i)
	}
	return ids
}

// Un lote inválido responde antes de tocar la base.
func TestBatchDoneValidatesBeforeTouchingRepo(t *testing.T) {
	t.Parallel()
	for _, ids := range [][]string{nil, {"act-1"}, {"act-1", "act-1"}, elevenIDs()} {
		f := fixture()
		svc, _ := newService(f)
		if err := svc.BatchDone(context.Background(), userA, ids); !errors.Is(err, kanban.ErrInvalidBatch) {
			t.Fatalf("BatchDone(%v) err = %v, want ErrInvalidBatch", ids, err)
		}
		if len(f.batches) != 0 {
			t.Fatalf("lote inválido tocó el repo: %+v", f.batches)
		}
	}
}

// El lote va al repo con el usuario y los ids; el sello lo pone el repo.
func TestBatchDoneSendsIDs(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	if err := svc.BatchDone(context.Background(), userA, []string{"act-1", "act-2"}); err != nil {
		t.Fatalf("BatchDone: %v", err)
	}
	if len(f.batches) != 1 {
		t.Fatalf("batches = %+v, want una llamada", f.batches)
	}
	b := f.batches[0]
	if b.userID != userA || strings.Join(b.ids, ",") != "act-1,act-2" {
		t.Fatalf("batch = %+v, want usuario A, act-1 y act-2", b)
	}
}

func TestBatchDoneReturnsRepoErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		err  error
	}{
		{name: "no encontrado (404)", err: kanban.ErrNotFound},
		{name: "no elegible (422)", err: kanban.ErrBatchNotEligible},
		{name: "otro error", err: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			f.fail["BatchDone"] = tt.err
			svc, _ := newService(f)
			if err := svc.BatchDone(context.Background(), userA, []string{"act-1", "act-2"}); !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
		})
	}
}

// El contexto propio se guarda al final de la lista del usuario, con código custom_<id> y, sin color, stone (RN-51). El de otro usuario no cambia.
func TestCreateContextStoresCustomContextAtEnd(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	got, err := svc.CreateContext(context.Background(), userA, "  Casa de mamá  ", nil)
	if err != nil {
		t.Fatalf("CreateContext: %v", err)
	}
	want := inbox.Context{ID: "new-1", Code: "custom_new-1", Name: "Casa de mamá", Color: inbox.ColorStone}
	if got != want {
		t.Fatalf("context = %+v, want %+v", got, want)
	}
	list := f.ctxByUser[userA]
	if len(list) != 3 || list[2] != want {
		t.Fatalf("contextos de A = %+v, want el nuevo al final", list)
	}
	if len(f.ctxByUser[userB]) != 1 {
		t.Fatalf("contextos de B = %+v, want sin cambios", f.ctxByUser[userB])
	}
	if f.seeded != 1 {
		t.Fatalf("seeded = %d, want 1", f.seeded)
	}
}

// Con color, el contexto nuevo lo guarda tal cual; cualquiera de la paleta vale.
func TestCreateContextStoresChosenColor(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	violet := "violet"
	got, err := svc.CreateContext(context.Background(), userA, "Casa", &violet)
	if err != nil {
		t.Fatalf("CreateContext: %v", err)
	}
	if got.Color != inbox.ColorViolet || f.ctxByUser[userA][2].Color != inbox.ColorViolet {
		t.Fatalf("color = %q, guardado = %q, want violet", got.Color, f.ctxByUser[userA][2].Color)
	}
}

func TestCreateContextValidatesNameBeforeTouchingRepo(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"", "   ", "Casa\x00", strings.Repeat("a", 61)} {
		f := fixture()
		svc, _ := newService(f)
		if _, err := svc.CreateContext(context.Background(), userA, name, nil); !errors.Is(err, kanban.ErrInvalidContextName) {
			t.Fatalf("CreateContext(%q) err = %v, want ErrInvalidContextName", name, err)
		}
		if f.seeded != 0 || len(f.ctxByUser[userA]) != 2 {
			t.Fatalf("nombre inválido tocó el repo: seeded=%d contextos=%d", f.seeded, len(f.ctxByUser[userA]))
		}
	}
}

// Un color fuera de la paleta, el vacío incluido, se rechaza antes de tocar el repo.
func TestCreateContextValidatesColorBeforeTouchingRepo(t *testing.T) {
	t.Parallel()
	for _, color := range []string{"", "pink", "RED", "#ff0000"} {
		f := fixture()
		svc, _ := newService(f)
		if _, err := svc.CreateContext(context.Background(), userA, "Casa", &color); !errors.Is(err, kanban.ErrInvalidContextColor) {
			t.Fatalf("CreateContext(color %q) err = %v, want ErrInvalidContextColor", color, err)
		}
		if f.seeded != 0 || len(f.ctxByUser[userA]) != 2 {
			t.Fatalf("color inválido tocó el repo: seeded=%d contextos=%d", f.seeded, len(f.ctxByUser[userA]))
		}
	}
}

func TestCreateContextErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(f *fakeRepo, ids *fakeIDs)
	}{
		{name: "sembrar falla", setup: func(f *fakeRepo, _ *fakeIDs) { f.fail["EnsureDefaults"] = errBoom }},
		{name: "generar id falla", setup: func(_ *fakeRepo, ids *fakeIDs) { ids.err = errBoom }},
		{name: "guardar falla", setup: func(f *fakeRepo, _ *fakeIDs) { f.fail["InsertContext"] = errBoom }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, ids := newService(f)
			tt.setup(f, ids)
			if _, err := svc.CreateContext(context.Background(), userA, "Casa", nil); !errors.Is(err, errBoom) {
				t.Fatalf("err = %v, want errBoom", err)
			}
		})
	}
}

// addOwnContext agrega un contexto propio de A; useOwnContext le pone una acción, que lo deja en uso.
func addOwnContext(f *fakeRepo) {
	f.addContext(userA, inbox.Context{ID: "ctx-propio", Code: "custom_ctx-propio", Name: "Taller", Color: inbox.ColorStone})
}

func useOwnContext(f *fakeRepo) {
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-propia", UserID: userA, Title: "Cambiar la canilla", ContextID: "ctx-propio"}})
}

// Un contexto propio de B: A no lo ve, así que responde como inexistente (RN-19).
func addForeignContext(f *fakeRepo) {
	f.addContext(userB, inbox.Context{ID: "ctx-ajeno-propio", Code: "custom_ctx-ajeno-propio", Name: "Ajeno", Color: inbox.ColorStone})
}

// Cambiar el nombre deja el código y el color, y devuelve el contexto (RN-42).
func TestUpdateContextChangesNameKeepsCode(t *testing.T) {
	t.Parallel()
	f := fixture()
	addOwnContext(f)
	svc, _ := newService(f)
	name := "  Casa de mamá  "
	got, err := svc.UpdateContext(context.Background(), userA, "ctx-propio", &name, nil)
	if err != nil {
		t.Fatalf("UpdateContext: %v", err)
	}
	want := inbox.Context{ID: "ctx-propio", Code: "custom_ctx-propio", Name: "Casa de mamá", Color: inbox.ColorStone}
	if got != want || f.ctxByUser[userA][2] != want {
		t.Fatalf("contexto = %+v, guardado = %+v, want %+v", got, f.ctxByUser[userA][2], want)
	}
}

// Una acción que usa el contexto no impide renombrarlo (RN-42): el nombre cambia y el código sigue.
func TestUpdateContextAllowedWhenInUse(t *testing.T) {
	t.Parallel()
	f := fixture()
	addOwnContext(f)
	useOwnContext(f)
	svc, _ := newService(f)
	name := "Casa"
	got, err := svc.UpdateContext(context.Background(), userA, "ctx-propio", &name, nil)
	if err != nil {
		t.Fatalf("UpdateContext en uso: %v", err)
	}
	if want := (inbox.Context{ID: "ctx-propio", Code: "custom_ctx-propio", Name: "Casa", Color: inbox.ColorStone}); got != want {
		t.Fatalf("contexto = %+v, want %+v", got, want)
	}
}

// El nombre se valida antes de tocar el repo: si no, la búsqueda fallida daría otro error.
func TestUpdateContextValidatesNameBeforeTouchingRepo(t *testing.T) {
	t.Parallel()
	f := fixture()
	addOwnContext(f)
	f.fail["FindContext"] = errBoom
	svc, _ := newService(f)
	for _, name := range []string{"", "   ", "Casa\x00", strings.Repeat("a", 61)} {
		if _, err := svc.UpdateContext(context.Background(), userA, "ctx-propio", &name, nil); !errors.Is(err, kanban.ErrInvalidContextName) {
			t.Fatalf("UpdateContext(%q) err = %v, want ErrInvalidContextName", name, err)
		}
	}
	if got := f.ctxByUser[userA][2].Name; got != "Taller" {
		t.Fatalf("nombre = %q, want Taller sin cambios", got)
	}
}

// El color se valida antes de tocar el repo. Vacío no vale al cambiar: el por defecto es solo al crear.
func TestUpdateContextValidatesColorBeforeTouchingRepo(t *testing.T) {
	t.Parallel()
	f := fixture()
	addOwnContext(f)
	f.fail["FindContext"] = errBoom
	svc, _ := newService(f)
	for _, color := range []string{"", "pink", "RED"} {
		if _, err := svc.UpdateContext(context.Background(), userA, "ctx-propio", nil, &color); !errors.Is(err, kanban.ErrInvalidContextColor) {
			t.Fatalf("UpdateContext(color %q) err = %v, want ErrInvalidContextColor", color, err)
		}
	}
	if got := f.ctxByUser[userA][2].Color; got != inbox.ColorStone {
		t.Fatalf("color = %q, want stone sin cambios", got)
	}
}

// Sin nombre ni color no hay nada que cambiar: responde kanban.ErrInvalidContextUpdate sin tocar el repo.
func TestUpdateContextNeedsNameOrColor(t *testing.T) {
	t.Parallel()
	f := fixture()
	addOwnContext(f)
	f.fail["FindContext"] = errBoom
	svc, _ := newService(f)
	if _, err := svc.UpdateContext(context.Background(), userA, "ctx-propio", nil, nil); !errors.Is(err, kanban.ErrInvalidContextUpdate) {
		t.Fatalf("err = %v, want ErrInvalidContextUpdate", err)
	}
}

// El color se cambia también en un predefinido: no es un renombrado (RN-42, RN-51).
func TestUpdateContextChangesColorOfSystemContext(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	color := "violet"
	got, err := svc.UpdateContext(context.Background(), userA, "ctx-rock", nil, &color)
	if err != nil {
		t.Fatalf("UpdateContext color en predefinido: %v", err)
	}
	want := inbox.Context{ID: "ctx-rock", Code: "rock", Name: "Roca", Color: inbox.ColorViolet, IsSystem: true}
	if got != want || f.ctxByUser[userA][0] != want {
		t.Fatalf("predefinido = %+v, guardado = %+v, want %+v", got, f.ctxByUser[userA][0], want)
	}
}

// Un predefinido no se renombra, ni siquiera junto con un color: no queda nada a medias (RN-42).
func TestUpdateContextSystemWithNameKeepsColor(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	name, color := "Casa", "violet"
	if _, err := svc.UpdateContext(context.Background(), userA, "ctx-rock", &name, &color); !errors.Is(err, kanban.ErrSystemContext) {
		t.Fatalf("err = %v, want ErrSystemContext", err)
	}
	if got := f.ctxByUser[userA][0]; got.Color != inbox.ColorRed || got.Name != "Roca" {
		t.Fatalf("predefinido = %+v, want Roca y red sin cambios", got)
	}
}

// Cambiar el color de un contexto ajeno responde como inexistente (RN-19).
func TestUpdateContextColorOfOtherUserIsNotFound(t *testing.T) {
	t.Parallel()
	f := fixture()
	addForeignContext(f)
	svc, _ := newService(f)
	color := "violet"
	if _, err := svc.UpdateContext(context.Background(), userA, "ctx-ajeno-propio", nil, &color); !errors.Is(err, inbox.ErrContextNotFound) {
		t.Fatalf("err = %v, want ErrContextNotFound", err)
	}
	if got := f.ctxByUser[userB][1]; got.Color != inbox.ColorStone {
		t.Fatalf("contexto ajeno = %+v, want stone sin cambios", got)
	}
}

func TestUpdateContextErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		contextID string
		setup     func(f *fakeRepo)
		fail      map[string]error
		want      error
	}{
		{name: "ajeno responde como inexistente", contextID: "ctx-ajeno-propio", setup: addForeignContext, want: inbox.ErrContextNotFound},
		{name: "inexistente", contextID: "no-existe", want: inbox.ErrContextNotFound},
		{name: "predefinido con nombre", contextID: "ctx-rock", want: kanban.ErrSystemContext},
		{name: "borrado antes de guardar", contextID: "ctx-propio", fail: map[string]error{"UpdateContext": kanban.ErrNotFound}, want: inbox.ErrContextNotFound},
		{name: "guardar falla", contextID: "ctx-propio", fail: map[string]error{"UpdateContext": errBoom}, want: errBoom},
		{name: "buscar falla", contextID: "ctx-propio", fail: map[string]error{"FindContext": errBoom}, want: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			addOwnContext(f)
			if tt.setup != nil {
				tt.setup(f)
			}
			for op, err := range tt.fail {
				f.fail[op] = err
			}
			svc, _ := newService(f)
			name := "Casa"
			if _, err := svc.UpdateContext(context.Background(), userA, tt.contextID, &name, nil); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

// Borrar un contexto propio sin acciones lo quita; los predefinidos quedan.
func TestDeleteContextRemovesUnusedCustomContext(t *testing.T) {
	t.Parallel()
	f := fixture()
	addOwnContext(f)
	svc, _ := newService(f)
	if err := svc.DeleteContext(context.Background(), userA, "ctx-propio"); err != nil {
		t.Fatalf("DeleteContext: %v", err)
	}
	if list := f.ctxByUser[userA]; len(list) != 2 || list[0].ID != "ctx-rock" || list[1].ID != "ctx-compu" {
		t.Fatalf("contextos de A = %+v, want los dos predefinidos", list)
	}
}

func TestDeleteContextErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		contextID string
		setup     func(f *fakeRepo)
		fail      map[string]error
		want      error
	}{
		{name: "ajeno responde como inexistente", contextID: "ctx-ajeno-propio", setup: addForeignContext, want: inbox.ErrContextNotFound},
		{name: "inexistente", contextID: "no-existe", want: inbox.ErrContextNotFound},
		{name: "predefinido", contextID: "ctx-rock", want: kanban.ErrSystemContext},
		{name: "en uso por una acción", contextID: "ctx-propio", setup: useOwnContext, want: kanban.ErrContextInUse},
		{name: "borrado antes de confirmar", contextID: "ctx-propio", fail: map[string]error{"DeleteContext": kanban.ErrNotFound}, want: inbox.ErrContextNotFound},
		{name: "borrar falla", contextID: "ctx-propio", fail: map[string]error{"DeleteContext": errBoom}, want: errBoom},
		{name: "buscar falla", contextID: "ctx-propio", fail: map[string]error{"FindContext": errBoom}, want: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			addOwnContext(f)
			if tt.setup != nil {
				tt.setup(f)
			}
			for op, err := range tt.fail {
				f.fail[op] = err
			}
			svc, _ := newService(f)
			if err := svc.DeleteContext(context.Background(), userA, tt.contextID); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

// El segmento nuevo va al final, después de los predefinidos, que se siembran antes.
func TestCreateSegmentAppendsAfterDefaults(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	got, err := svc.CreateSegment(context.Background(), userA, "  Laboral  ")
	if err != nil {
		t.Fatalf("CreateSegment: %v", err)
	}
	want := inbox.Segment{ID: "new-1", Name: "Laboral"}
	if got != want {
		t.Fatalf("segmento = %+v, want %+v", got, want)
	}
	list := f.segsByUser[userA]
	if len(list) != 3 || list[0].Name != "Trabajo" || list[1].Name != "Personal" || list[2] != want {
		t.Fatalf("segmentos de A = %+v, want los predefinidos y el nuevo al final", list)
	}
	if f.seeded != 1 {
		t.Fatalf("seeded = %d, want 1", f.seeded)
	}
}

func TestCreateSegmentValidatesNameBeforeTouchingRepo(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"", "   ", "Casa\x00", strings.Repeat("a", 61)} {
		f := fixture()
		svc, _ := newService(f)
		if _, err := svc.CreateSegment(context.Background(), userA, name); !errors.Is(err, kanban.ErrInvalidSegmentName) {
			t.Fatalf("CreateSegment(%q) err = %v, want ErrInvalidSegmentName", name, err)
		}
		if f.seeded != 0 || len(f.segsByUser[userA]) != 0 {
			t.Fatalf("nombre inválido tocó el repo: seeded=%d segmentos=%d", f.seeded, len(f.segsByUser[userA]))
		}
	}
}

func TestCreateSegmentErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(f *fakeRepo, ids *fakeIDs)
		want  error
	}{
		{name: "sembrar falla", setup: func(f *fakeRepo, _ *fakeIDs) { f.fail["EnsureDefaults"] = errBoom }, want: errBoom},
		{name: "generar id falla", setup: func(_ *fakeRepo, ids *fakeIDs) { ids.err = errBoom }, want: errBoom},
		{name: "guardar falla", setup: func(f *fakeRepo, _ *fakeIDs) { f.fail["InsertSegment"] = errBoom }, want: errBoom},
		{name: "nombre repetido", setup: func(f *fakeRepo, _ *fakeIDs) { f.fail["InsertSegment"] = kanban.ErrSegmentNameTaken }, want: kanban.ErrSegmentNameTaken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, ids := newService(f)
			tt.setup(f, ids)
			if _, err := svc.CreateSegment(context.Background(), userA, "Laboral"); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

// Renombrar cambia el nombre del segmento del usuario y lo devuelve con el mismo id.
func TestRenameSegmentChangesName(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	if _, err := svc.Segments(context.Background(), userA); err != nil {
		t.Fatalf("Segments: %v", err)
	}
	got, err := svc.RenameSegment(context.Background(), userA, "seg-trabajo", "  Oficina ")
	if err != nil {
		t.Fatalf("RenameSegment: %v", err)
	}
	want := inbox.Segment{ID: "seg-trabajo", Name: "Oficina", SortOrder: 1}
	if got != want || f.segsByUser[userA][0] != want {
		t.Fatalf("segmento = %+v, guardado = %+v, want %+v", got, f.segsByUser[userA][0], want)
	}
}

func TestRenameSegmentErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		segmentID string
		newName   string
		fail      error
		want      error
	}{
		{name: "ajeno responde como inexistente", segmentID: "seg-ajeno", newName: "Oficina", want: inbox.ErrSegmentNotFound},
		{name: "inexistente", segmentID: "no-existe", newName: "Oficina", want: inbox.ErrSegmentNotFound},
		{name: "nombre inválido no llega a la base", segmentID: "seg-trabajo", newName: " ", fail: errBoom, want: kanban.ErrInvalidSegmentName},
		{name: "nombre repetido", segmentID: "seg-trabajo", newName: "Personal", fail: kanban.ErrSegmentNameTaken, want: kanban.ErrSegmentNameTaken},
		{name: "guardar falla", segmentID: "seg-trabajo", newName: "Oficina", fail: errBoom, want: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, _ := newService(f)
			if _, err := svc.Segments(context.Background(), userA); err != nil {
				t.Fatalf("Segments: %v", err)
			}
			if tt.fail != nil {
				f.fail["RenameSegment"] = tt.fail
			}
			if _, err := svc.RenameSegment(context.Background(), userA, tt.segmentID, tt.newName); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

// Borrar un segmento sin proyectos ni acciones lo quita de la lista.
func TestDeleteSegmentRemovesUnusedSegment(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	created, err := svc.CreateSegment(context.Background(), userA, "Laboral")
	if err != nil {
		t.Fatalf("CreateSegment: %v", err)
	}
	if err := svc.DeleteSegment(context.Background(), userA, created.ID); err != nil {
		t.Fatalf("DeleteSegment: %v", err)
	}
	list := f.segsByUser[userA]
	if len(list) != 2 || list[0].Name != "Trabajo" || list[1].Name != "Personal" {
		t.Fatalf("segmentos de A = %+v, want Trabajo y Personal", list)
	}
}

func TestDeleteSegmentErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		userID    string
		segmentID string
		setup     func(f *fakeRepo)
		fail      error
		want      error
	}{
		{name: "en uso por un proyecto", userID: userA, segmentID: "seg-trabajo", want: kanban.ErrSegmentInUse},
		{name: "en uso por una acción", userID: userA, segmentID: "seg-personal", want: kanban.ErrSegmentInUse, setup: func(f *fakeRepo) {
			f.projects = nil
			f.addAction(fakeAction{na: inbox.NextAction{ID: "act-x", UserID: userA, Title: "Llamar", SegmentID: "seg-personal"}})
		}},
		{name: "ajeno responde como inexistente", userID: userA, segmentID: "seg-ajeno", want: inbox.ErrSegmentNotFound},
		{name: "inexistente", userID: userA, segmentID: "no-existe", want: inbox.ErrSegmentNotFound},
		{name: "el último del usuario", userID: userB, segmentID: "seg-ajeno", want: kanban.ErrLastSegment},
		{name: "borrar falla", userID: userA, segmentID: "seg-trabajo", fail: errBoom, want: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, _ := newService(f)
			if _, err := svc.Segments(context.Background(), tt.userID); err != nil {
				t.Fatalf("Segments: %v", err)
			}
			if tt.setup != nil {
				tt.setup(f)
			}
			if tt.fail != nil {
				f.fail["DeleteSegment"] = tt.fail
			}
			if err := svc.DeleteSegment(context.Background(), tt.userID, tt.segmentID); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

// Un usuario sin segmentos ve los dos por defecto: Segments siembra antes de listar.
func TestSegmentsSeedsDefaultsBeforeListing(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	segs, err := svc.Segments(context.Background(), userA)
	if err != nil {
		t.Fatalf("Segments: %v", err)
	}
	if f.seeded != 1 {
		t.Fatalf("seeded = %d, want 1", f.seeded)
	}
	if len(segs) != 2 || segs[0].Name != "Trabajo" || segs[1].Name != "Personal" {
		t.Fatalf("segmentos = %+v, want Trabajo y Personal en orden", segs)
	}
}

// Los segmentos son del usuario: los de otro no aparecen (RN-19).
func TestSegmentsListsOnlyOwnSegments(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	own, err := svc.Segments(context.Background(), userA)
	if err != nil {
		t.Fatalf("Segments A: %v", err)
	}
	for _, s := range own {
		if s.ID == "seg-ajeno" {
			t.Fatalf("segmentos de A = %+v, no deben incluir el ajeno", own)
		}
	}
	other, err := svc.Segments(context.Background(), userB)
	if err != nil || len(other) != 1 || other[0].ID != "seg-ajeno" {
		t.Fatalf("segmentos de B = %+v, %v; want solo seg-ajeno", other, err)
	}
}

func TestSegmentsErrors(t *testing.T) {
	t.Parallel()
	for _, op := range []string{"EnsureDefaults", "ListSegments"} {
		t.Run(op, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			f.fail[op] = errBoom
			svc, _ := newService(f)
			if _, err := svc.Segments(context.Background(), userA); !errors.Is(err, errBoom) {
				t.Fatalf("err = %v, want errBoom", err)
			}
		})
	}
}

// Los proyectos son del usuario: el de otro no aparece (RN-19). Sin estado, vienen todos con su conteo de acciones.
func TestProjectsListsOnlyOwnProjects(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	projs, err := svc.Projects(context.Background(), userA, nil)
	if err != nil {
		t.Fatalf("Projects: %v", err)
	}
	if len(projs) != 2 || projs[0].ID != "proj-1" || projs[1].ID != "proj-futuro" {
		t.Fatalf("proyectos = %+v, want proj-1 y proj-futuro", projs)
	}
	if p := projs[0]; p.SegmentID != "seg-trabajo" || p.Title != "Renovar licencia" || p.Status != inbox.ProjectActive || p.ActionsTotal != 3 || p.ActionsDone != 1 {
		t.Fatalf("proj-1 = %+v, want segmento, título, estado y conteo del repo", p)
	}
}

// El estado pedido llega al repo y filtra.
func TestProjectsFiltersByStatus(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	future := inbox.ProjectFuture
	projs, err := svc.Projects(context.Background(), userA, &future)
	if err != nil {
		t.Fatalf("Projects: %v", err)
	}
	if len(projs) != 1 || projs[0].ID != "proj-futuro" {
		t.Fatalf("proyectos = %+v, want solo proj-futuro", projs)
	}
}

func TestProjectsError(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.fail["ListProjects"] = errBoom
	svc, _ := newService(f)
	if _, err := svc.Projects(context.Background(), userA, nil); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
}

// El detalle trae el proyecto con su conteo y solo sus acciones: no las de otro proyecto del usuario.
func TestProjectDetailReturnsProjectWithItsActions(t *testing.T) {
	t.Parallel()
	f := fixture()
	proj1, projFuture := "proj-1", "proj-futuro"
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-proj", UserID: userA, Title: "Del proyecto", ContextID: "ctx-compu", ProjectID: &proj1}})
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-hecha", UserID: userA, Title: "Del proyecto y hecha", ContextID: "ctx-rock", ProjectID: &proj1}, done: true})
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-otro", UserID: userA, Title: "De otro proyecto", ContextID: "ctx-compu", ProjectID: &projFuture}})
	svc, _ := newService(f)
	d, err := svc.ProjectDetail(context.Background(), userA, "proj-1")
	if err != nil {
		t.Fatalf("ProjectDetail: %v", err)
	}
	if d.Project.ID != "proj-1" || d.Project.ActionsTotal != 3 || d.Project.ActionsDone != 1 {
		t.Fatalf("proyecto = %+v, want proj-1 con su conteo", d.Project)
	}
	// El done de la acción llega tal cual del repo: la hecha sale con Done true.
	if len(d.Actions) != 2 || d.Actions[0].ID != "act-proj" || d.Actions[0].Done || d.Actions[1].ID != "act-hecha" || !d.Actions[1].Done {
		t.Fatalf("acciones = %+v, want act-proj abierta y act-hecha con Done", d.Actions)
	}
}

// Un proyecto ajeno o inexistente es inbox.ErrProjectNotFound (RN-19): no se distingue de uno que no existe.
func TestProjectDetailNotFound(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"proj-ajeno", "proj-inexistente"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			svc, _ := newService(fixture())
			if _, err := svc.ProjectDetail(context.Background(), userA, id); !errors.Is(err, inbox.ErrProjectNotFound) {
				t.Fatalf("err = %v, want inbox.ErrProjectNotFound", err)
			}
		})
	}
}

// Un error del repo que no es de no encontrado sube tal cual, sin confundirse con ErrProjectNotFound.
func TestProjectDetailError(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.fail["FindProjectDetail"] = errBoom
	svc, _ := newService(f)
	_, err := svc.ProjectDetail(context.Background(), userA, "proj-1")
	if !errors.Is(err, errBoom) || errors.Is(err, inbox.ErrProjectNotFound) {
		t.Fatalf("err = %v, want errBoom y no ErrProjectNotFound", err)
	}
}

// El cambio llega al repo con el usuario, el proyecto, el destino y la confirmación; devuelve el proyecto con el estado nuevo.
func TestUpdateProjectStatusPassesCommandToRepo(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	p, err := svc.UpdateProjectStatus(context.Background(), userA, "proj-1", inbox.ProjectCompleted, true, nil)
	if err != nil {
		t.Fatalf("UpdateProjectStatus: %v", err)
	}
	if p.ID != "proj-1" || p.Status != inbox.ProjectCompleted {
		t.Fatalf("proyecto = %+v, want proj-1 completed", p)
	}
	if len(f.statusSets) != 1 {
		t.Fatalf("llamadas al repo = %+v, want una", f.statusSets)
	}
	c := f.statusSets[0]
	if c.userID != userA || c.projectID != "proj-1" || c.status != inbox.ProjectCompleted || !c.closeOpen {
		t.Fatalf("llamada = %+v, want usuario A, proj-1, completed y closeOpen", c)
	}
}

// Un proyecto ajeno o inexistente es inbox.ErrProjectNotFound (RN-19) y no cambia nada.
func TestUpdateProjectStatusNotFound(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"proj-ajeno", "proj-inexistente"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			svc, _ := newService(fixture())
			if _, err := svc.UpdateProjectStatus(context.Background(), userA, id, inbox.ProjectArchived, false, nil); !errors.Is(err, inbox.ErrProjectNotFound) {
				t.Fatalf("err = %v, want inbox.ErrProjectNotFound", err)
			}
		})
	}
}

// El cierre bloqueado (RN-31) sube como kanban.OpenActionsError con el conteo, sin pasar a ErrProjectNotFound.
func TestUpdateProjectStatusKeepsOpenActionsError(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.fail["UpdateProjectStatus"] = kanban.OpenActionsError{Count: 2}
	svc, _ := newService(f)
	_, err := svc.UpdateProjectStatus(context.Background(), userA, "proj-1", inbox.ProjectCompleted, false, nil)
	var open kanban.OpenActionsError
	if !errors.As(err, &open) || open.Count != 2 || errors.Is(err, inbox.ErrProjectNotFound) {
		t.Fatalf("err = %v, want OpenActionsError{Count: 2}", err)
	}
}

// Un error del repo que no es de no encontrado ni de cierre sube sin confundirse con ErrProjectNotFound.
func TestUpdateProjectStatusError(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.fail["UpdateProjectStatus"] = errBoom
	svc, _ := newService(f)
	_, err := svc.UpdateProjectStatus(context.Background(), userA, "proj-1", inbox.ProjectActive, false, nil)
	if !errors.Is(err, errBoom) || errors.Is(err, inbox.ErrProjectNotFound) {
		t.Fatalf("err = %v, want errBoom y no ErrProjectNotFound", err)
	}
}

// Pausar es un cambio de estado como los demás: el app lo pasa al repo sin cierre ni confirmación (RN-46).
func TestUpdateProjectStatusPaused(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	p, err := svc.UpdateProjectStatus(context.Background(), userA, "proj-1", inbox.ProjectPaused, false, nil)
	if err != nil || p.Status != inbox.ProjectPaused {
		t.Fatalf("got %+v, %v; want proj-1 paused", p, err)
	}
	if len(f.statusSets) != 1 || f.statusSets[0].status != inbox.ProjectPaused || f.statusSets[0].closeOpen {
		t.Fatalf("llamadas al repo = %+v, want una a paused sin confirmación", f.statusSets)
	}
}

// postponeFixture es el fixture con la fecha objetivo del proyecto activo de A: 2026-12-20.
func postponeFixture() *fakeRepo {
	f := fixture()
	f.projects[0].TargetDate = datePtr("2026-12-20")
	return f
}

// La nueva fecha se guarda al inicio de ese día en la zona del usuario (ADR-0014), el motivo recortado y el instante que sella el repo; vuelve con la fecha que había (RN-47).
func TestPostponeTargetDateStoresPostponement(t *testing.T) {
	t.Parallel()
	f := postponeFixture()
	svc, _ := newService(f)
	got, err := svc.PostponeTargetDate(context.Background(), userA, "proj-1", "2026-12-31", "  Se retrasó el proveedor  ")
	if err != nil {
		t.Fatalf("PostponeTargetDate: %v", err)
	}
	if got.ID != "new-1" || !got.PreviousDate.Equal(dayStart("2026-12-20")) || !got.NewDate.Equal(dayStart("2026-12-31")) || got.Reason != "Se retrasó el proveedor" || !got.PostponedAt.Equal(now) {
		t.Fatalf("postergación = %+v, want new-1, de 2026-12-20 a 2026-12-31, motivo recortado y now", got)
	}
	if len(f.postponed) != 1 || f.postponed[0].userID != userA || f.postponed[0].projectID != "proj-1" {
		t.Fatalf("llamadas al repo = %+v, want una de A en proj-1", f.postponed)
	}
	if c := f.postponed[0].postponement; c.ID != "new-1" || !c.NewDate.Equal(dayStart("2026-12-31")) || c.Reason != "Se retrasó el proveedor" || !c.PostponedAt.IsZero() {
		t.Fatalf("pedido al repo = %+v, want id, nueva fecha y motivo recortado, sin PostponedAt (lo sella el repo)", c)
	}
}

// Cada campo inválido suma su error y, con alguno, no se toca el repo. Una fecha mal escrita es kanban.ErrInvalidNewDate (campo new_date), no la de la fecha objetivo.
func TestPostponeTargetDateValidatesBeforeTouchingRepo(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		date, why  string
		wantErrors []error
	}{
		{name: "fecha mal escrita", date: "31/12/2026", why: "Motivo", wantErrors: []error{kanban.ErrInvalidNewDate}},
		{name: "fecha vacía", date: "", why: "Motivo", wantErrors: []error{kanban.ErrInvalidNewDate}},
		{name: "motivo vacío", date: "2026-12-31", why: "  ", wantErrors: []error{kanban.ErrInvalidPostponementReason}},
		{name: "motivo de 501 caracteres", date: "2026-12-31", why: strings.Repeat("a", 501), wantErrors: []error{kanban.ErrInvalidPostponementReason}},
		{name: "los dos", date: "x", why: "", wantErrors: []error{kanban.ErrInvalidNewDate, kanban.ErrInvalidPostponementReason}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := postponeFixture()
			f.fail["PostponeTargetDate"] = errBoom // si se llamara, el error sería otro
			svc, ids := newService(f)
			_, err := svc.PostponeTargetDate(context.Background(), userA, "proj-1", tt.date, tt.why)
			for _, want := range tt.wantErrors {
				if !errors.Is(err, want) {
					t.Fatalf("err = %v, want %v", err, want)
				}
			}
			if errors.Is(err, errBoom) || errors.Is(err, kanban.ErrInvalidTargetDate) || ids.n != 0 {
				t.Fatalf("err = %v, ids = %d; want solo los errores de validación y ningún id generado", err, ids.n)
			}
		})
	}
}

// Un proyecto ajeno o inexistente es inbox.ErrProjectNotFound (RN-19) y no cambia nada.
func TestPostponeTargetDateNotFound(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"proj-ajeno", "proj-inexistente"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			f := postponeFixture()
			svc, _ := newService(f)
			if _, err := svc.PostponeTargetDate(context.Background(), userA, id, "2026-12-31", "Motivo"); !errors.Is(err, inbox.ErrProjectNotFound) {
				t.Fatalf("err = %v, want inbox.ErrProjectNotFound", err)
			}
			if f.projects[0].TargetDate == nil || !f.projects[0].TargetDate.Equal(dayStart("2026-12-20")) {
				t.Fatalf("fecha objetivo = %v, want 2026-12-20 sin cambios", f.projects[0].TargetDate)
			}
		})
	}
}

// Lo que decide el repo (sin fecha objetivo, fecha no posterior) y cualquier otro error suben envueltos, sin confundirse con ErrProjectNotFound.
func TestPostponeTargetDateRepoErrors(t *testing.T) {
	t.Parallel()
	for _, repoErr := range []error{kanban.ErrNoTargetDate, kanban.ErrInvalidPostponementDate, errBoom} {
		t.Run(repoErr.Error(), func(t *testing.T) {
			t.Parallel()
			f := postponeFixture()
			f.fail["PostponeTargetDate"] = repoErr
			svc, _ := newService(f)
			if _, err := svc.PostponeTargetDate(context.Background(), userA, "proj-1", "2026-12-31", "Motivo"); !errors.Is(err, repoErr) || errors.Is(err, inbox.ErrProjectNotFound) {
				t.Fatalf("err = %v, want %v y no ErrProjectNotFound", err, repoErr)
			}
		})
	}
}

// Sin la zona del usuario, o sin id, no se guarda nada (ADR-0014).
func TestPostponeTargetDateSetupErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		setup   func(f *fakeRepo, ids *fakeIDs)
		wantErr error // nil: basta con que haya error
	}{
		{name: "leer zona falla", setup: func(f *fakeRepo, _ *fakeIDs) { f.fail["UserTimezone"] = errBoom }, wantErr: errBoom},
		{name: "zona inválida", setup: func(f *fakeRepo, _ *fakeIDs) { f.timezones[userA] = "Mars/Olympus" }},
		{name: "generar id falla", setup: func(_ *fakeRepo, ids *fakeIDs) { ids.err = errBoom }, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := postponeFixture()
			svc, ids := newService(f)
			tt.setup(f, ids)
			_, err := svc.PostponeTargetDate(context.Background(), userA, "proj-1", "2026-12-31", "Motivo")
			if err == nil || (tt.wantErr != nil && !errors.Is(err, tt.wantErr)) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(f.postponed) != 0 {
				t.Fatalf("sin zona o id guardó %+v", f.postponed)
			}
		})
	}
}

// Un fallo al calcular el inicio de la nueva fecha sube como kanban.ErrInvalidNewDate (422) con la causa envuelta, y no guarda nada. No va en paralelo: el seam es global.
func TestPostponeTargetDateStartOfDayError(t *testing.T) {
	failStartOfDay(t, "2026-12-31")
	f := postponeFixture()
	svc, _ := newService(f)
	if _, err := svc.PostponeTargetDate(context.Background(), userA, "proj-1", "2026-12-31", "Motivo"); !errors.Is(err, kanban.ErrInvalidNewDate) || !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want kanban.ErrInvalidNewDate y errBoom (la causa)", err)
	}
	if len(f.postponed) != 0 {
		t.Fatalf("guardó %+v", f.postponed)
	}
}

// El orden llega al repo con el usuario del token y los ids tal como vinieron (RN-44).
func TestReorderFutureProjectsPassesOrderToRepo(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	if err := svc.ReorderFutureProjects(context.Background(), userA, []string{"proj-b", "proj-a"}); err != nil {
		t.Fatalf("ReorderFutureProjects: %v", err)
	}
	if len(f.reorders) != 1 {
		t.Fatalf("llamadas al repo = %+v, want una", f.reorders)
	}
	if c := f.reorders[0]; c.userID != userA || strings.Join(c.ids, ",") != "proj-b,proj-a" {
		t.Fatalf("llamada = %+v, want usuario A y proj-b, proj-a", c)
	}
}

// El orden inválido (422) y un error del repo suben envueltos, sin confundirse.
func TestReorderFutureProjectsErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		err  error
	}{
		{name: "orden inválido (422)", err: kanban.ErrInvalidFutureOrder},
		{name: "otro error", err: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			f.fail["ReorderFutureProjects"] = tt.err
			svc, _ := newService(f)
			if err := svc.ReorderFutureProjects(context.Background(), userA, []string{"proj-futuro"}); !errors.Is(err, tt.err) {
				t.Fatalf("err = %v, want %v", err, tt.err)
			}
		})
	}
}

// withSegments da a A los segmentos sembrados, para que CreateProject encuentre el suyo.
func withSegments(f *fakeRepo) *fakeRepo {
	f.segsByUser[userA] = []inbox.Segment{{ID: "seg-trabajo", Name: "Trabajo", SortOrder: 1}}
	return f
}

// El proyecto se guarda con el usuario del token, el título recortado, active por defecto, descripción vacía como nil y sin fecha. No siembra: el segmento ya existe.
func TestCreateProjectStoresProjectWithDefaults(t *testing.T) {
	t.Parallel()
	f := withSegments(fixture())
	svc, _ := newService(f)
	got, err := svc.CreateProject(context.Background(), userA, inbound.CreateProjectCommand{Title: "  Armar el huerto  ", SegmentID: "seg-trabajo", Description: "  "})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	want := inbox.Project{ID: "new-1", UserID: userA, SegmentID: "seg-trabajo", Title: "Armar el huerto", Status: inbox.ProjectActive}
	if got != want {
		t.Fatalf("proyecto = %+v, want %+v", got, want)
	}
	if last := f.projects[len(f.projects)-1]; last != want {
		t.Fatalf("guardado = %+v, want %+v", last, want)
	}
	if f.seeded != 0 {
		t.Fatalf("seeded = %d, want 0", f.seeded)
	}
}

func TestCreateProjectStoresOptionalFields(t *testing.T) {
	t.Parallel()
	f := withSegments(fixture())
	svc, _ := newService(f)
	got, err := svc.CreateProject(context.Background(), userA, inbound.CreateProjectCommand{
		Title: "Viaje a Mendoza", SegmentID: "seg-trabajo", Status: strPtr("future"), Description: "  Reservar en marzo ", TargetDate: strPtr("2027-03-15"),
	})
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	if got.Status != inbox.ProjectFuture || got.Description == nil || *got.Description != "Reservar en marzo" {
		t.Fatalf("proyecto = %+v, want future y descripción recortada", got)
	}
	if want := dayStart("2027-03-15"); got.TargetDate == nil || !got.TargetDate.Equal(want) {
		t.Fatalf("fecha = %v, want %v", got.TargetDate, want)
	}
}

// Un pedido inválido responde antes de buscar el segmento ni guardar.
func TestCreateProjectValidatesBeforeTouchingRepo(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		cmd     inbound.CreateProjectCommand
		wantErr error
	}{
		{name: "título vacío", cmd: inbound.CreateProjectCommand{Title: "  ", SegmentID: "seg-trabajo"}, wantErr: kanban.ErrInvalidProjectTitle},
		{name: "título de 201 caracteres", cmd: inbound.CreateProjectCommand{Title: strings.Repeat("a", 201), SegmentID: "seg-trabajo"}, wantErr: kanban.ErrInvalidProjectTitle},
		{name: "estado completed", cmd: inbound.CreateProjectCommand{Title: "Proyecto", SegmentID: "seg-trabajo", Status: strPtr("completed")}, wantErr: kanban.ErrInvalidProjectStatus},
		{name: "estado archived", cmd: inbound.CreateProjectCommand{Title: "Proyecto", SegmentID: "seg-trabajo", Status: strPtr("archived")}, wantErr: kanban.ErrInvalidProjectStatus},
		{name: "descripción con NUL", cmd: inbound.CreateProjectCommand{Title: "Proyecto", SegmentID: "seg-trabajo", Description: "a\x00"}, wantErr: kanban.ErrInvalidProjectDescription},
		{name: "descripción de 5001 caracteres", cmd: inbound.CreateProjectCommand{Title: "Proyecto", SegmentID: "seg-trabajo", Description: strings.Repeat("a", 5001)}, wantErr: kanban.ErrInvalidProjectDescription},
		{name: "fecha inválida", cmd: inbound.CreateProjectCommand{Title: "Proyecto", SegmentID: "seg-trabajo", TargetDate: strPtr("15/03/2027")}, wantErr: kanban.ErrInvalidTargetDate},
		{name: "estado vacío explícito", cmd: inbound.CreateProjectCommand{Title: "Proyecto", SegmentID: "seg-trabajo", Status: strPtr("")}, wantErr: kanban.ErrInvalidProjectStatus},
		{name: "fecha vacía explícita", cmd: inbound.CreateProjectCommand{Title: "Proyecto", SegmentID: "seg-trabajo", TargetDate: strPtr("")}, wantErr: kanban.ErrInvalidTargetDate},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := withSegments(fixture())
			f.fail["FindSegment"] = errBoom // si se llamara, el error sería otro
			svc, _ := newService(f)
			before := len(f.projects)
			if _, err := svc.CreateProject(context.Background(), userA, tt.cmd); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(f.projects) != before {
				t.Fatalf("pedido inválido guardó un proyecto: %+v", f.projects)
			}
		})
	}
}

// Cada campo inválido suma su error: el cliente los ve todos juntos. Con campos inválidos no se busca el segmento, aunque sea ajeno.
func TestCreateProjectAccumulatesFieldErrors(t *testing.T) {
	t.Parallel()
	f := withSegments(fixture())
	svc, _ := newService(f)
	_, err := svc.CreateProject(context.Background(), userA, inbound.CreateProjectCommand{Title: " ", SegmentID: "seg-ajeno", Status: strPtr("completed"), Description: "a\x00", TargetDate: strPtr("x")})
	for _, want := range []error{kanban.ErrInvalidProjectTitle, kanban.ErrInvalidProjectStatus, kanban.ErrInvalidProjectDescription, kanban.ErrInvalidTargetDate} {
		if !errors.Is(err, want) {
			t.Fatalf("err = %v, want que incluya %v", err, want)
		}
	}
	if errors.Is(err, inbox.ErrSegmentNotFound) {
		t.Fatalf("err = %v, no debe mirar el segmento", err)
	}
}

// Un segmento inexistente o de otro usuario responde segment-not-found (RN-19) y no guarda nada.
func TestCreateProjectRejectsForeignSegment(t *testing.T) {
	t.Parallel()
	for _, segID := range []string{"seg-ajeno", "nope"} {
		f := withSegments(fixture())
		svc, _ := newService(f)
		before := len(f.projects)
		_, err := svc.CreateProject(context.Background(), userA, inbound.CreateProjectCommand{Title: "Proyecto", SegmentID: segID})
		if !errors.Is(err, inbox.ErrSegmentNotFound) {
			t.Fatalf("segmento %q: err = %v, want ErrSegmentNotFound", segID, err)
		}
		if len(f.projects) != before {
			t.Fatalf("segmento %q: guardó un proyecto: %+v", segID, f.projects)
		}
	}
}

// Si el segmento se borra entre buscarlo y guardar, la FK responde kanban.ErrNotFound: el cliente recibe segment-not-found.
func TestCreateProjectSegmentDeletedBeforeInsert(t *testing.T) {
	t.Parallel()
	f := withSegments(fixture())
	f.fail["InsertProject"] = kanban.ErrNotFound
	svc, _ := newService(f)
	_, err := svc.CreateProject(context.Background(), userA, inbound.CreateProjectCommand{Title: "Proyecto", SegmentID: "seg-trabajo"})
	if !errors.Is(err, inbox.ErrSegmentNotFound) {
		t.Fatalf("err = %v, want ErrSegmentNotFound", err)
	}
}

func TestCreateProjectErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(f *fakeRepo, ids *fakeIDs)
	}{
		{name: "buscar segmento falla", setup: func(f *fakeRepo, _ *fakeIDs) { f.fail["FindSegment"] = errBoom }},
		{name: "generar id falla", setup: func(_ *fakeRepo, ids *fakeIDs) { ids.err = errBoom }},
		{name: "guardar falla", setup: func(f *fakeRepo, _ *fakeIDs) { f.fail["InsertProject"] = errBoom }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := withSegments(fixture())
			svc, ids := newService(f)
			tt.setup(f, ids)
			if _, err := svc.CreateProject(context.Background(), userA, inbound.CreateProjectCommand{Title: "Proyecto", SegmentID: "seg-trabajo"}); !errors.Is(err, errBoom) {
				t.Fatalf("err = %v, want errBoom", err)
			}
		})
	}
}

// Con fecha objetivo, el día se guarda al inicio de ese día en la zona del usuario: si la zona no se lee o no carga, no se guarda el proyecto (ADR-0014).
func TestCreateProjectTargetDateNeedsUserZone(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		setup   func(f *fakeRepo)
		wantErr error // nil: basta con que haya error
	}{
		{name: "leer zona falla", setup: func(f *fakeRepo) { f.fail["UserTimezone"] = errBoom }, wantErr: errBoom},
		{name: "zona inválida", setup: func(f *fakeRepo) { f.timezones[userA] = "Mars/Olympus" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := withSegments(fixture())
			tt.setup(f)
			svc, _ := newService(f)
			before := len(f.projects)
			_, err := svc.CreateProject(context.Background(), userA, inbound.CreateProjectCommand{Title: "Proyecto", SegmentID: "seg-trabajo", TargetDate: strPtr("2027-03-15")})
			if err == nil || (tt.wantErr != nil && !errors.Is(err, tt.wantErr)) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(f.projects) != before {
				t.Fatalf("sin zona guardó un proyecto: %+v", f.projects)
			}
		})
	}
}

// Un fallo al calcular el inicio de la fecha objetivo sube como kanban.ErrInvalidTargetDate (422, ADR-0014) con la causa envuelta. No va en paralelo: el seam es global.
func TestCreateProjectTargetDateStartOfDayError(t *testing.T) {
	failStartOfDay(t, "2027-03-15")
	svc, _ := newService(fixture())
	if _, err := svc.CreateProject(context.Background(), userA, inbound.CreateProjectCommand{Title: "Proyecto", SegmentID: "seg-trabajo", TargetDate: strPtr("2027-03-15")}); !errors.Is(err, kanban.ErrInvalidTargetDate) || !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want kanban.ErrInvalidTargetDate y errBoom (la causa)", err)
	}
}

// CreateNextAction normaliza el título y guarda la acción con el id generado y el usuario del token. El segmento lo pone el repo, del proyecto.
func TestCreateNextActionStoresNormalizedTitle(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	got, err := svc.CreateNextAction(context.Background(), userA, inbound.CreateNextActionCommand{Title: "  Llamar al banco  ", ContextID: "ctx-compu", ProjectID: "proj-1"})
	if err != nil {
		t.Fatalf("CreateNextAction: %v", err)
	}
	if got.ID != "new-1" || got.UserID != userA || got.Title != "Llamar al banco" || got.ContextID != "ctx-compu" || got.SegmentID != "seg-trabajo" || got.ProjectID == nil || *got.ProjectID != "proj-1" {
		t.Fatalf("acción = %+v, want Llamar al banco en proj-1 con segmento seg-trabajo", got)
	}
	if len(f.inserted) != 1 || f.inserted[0] != got {
		t.Fatalf("guardado = %+v, want la acción devuelta", f.inserted)
	}
}

// Un título vacío tras recortar o de más de 200 caracteres responde inbox.ErrInvalidTitle antes de tocar el repo.
func TestCreateNextActionValidatesTitleBeforeTouchingRepo(t *testing.T) {
	t.Parallel()
	for name, title := range map[string]string{"vacío": "", "solo espacios": "   ", "201 caracteres": strings.Repeat("a", 201)} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			f.fail["InsertNextAction"] = errBoom // si se llamara, el error sería otro
			svc, _ := newService(f)
			if _, err := svc.CreateNextAction(context.Background(), userA, inbound.CreateNextActionCommand{Title: title, ContextID: "ctx-compu", ProjectID: "proj-1"}); !errors.Is(err, inbox.ErrInvalidTitle) {
				t.Fatalf("err = %v, want inbox.ErrInvalidTitle", err)
			}
			if len(f.inserted) != 0 {
				t.Fatalf("pedido inválido guardó %+v", f.inserted)
			}
		})
	}
}

// Un proyecto o un contexto ajenos o inexistentes responden lo que da el repo y no guardan nada (RN-19).
func TestCreateNextActionRejectsForeignOrMissingProjectOrContext(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		cmd     inbound.CreateNextActionCommand
		wantErr error
	}{
		{name: "proyecto ajeno", cmd: inbound.CreateNextActionCommand{Title: "Llamar", ContextID: "ctx-compu", ProjectID: "proj-ajeno"}, wantErr: inbox.ErrProjectNotFound},
		{name: "proyecto inexistente", cmd: inbound.CreateNextActionCommand{Title: "Llamar", ContextID: "ctx-compu", ProjectID: "proj-nope"}, wantErr: inbox.ErrProjectNotFound},
		{name: "contexto ajeno", cmd: inbound.CreateNextActionCommand{Title: "Llamar", ContextID: "ctx-ajeno", ProjectID: "proj-1"}, wantErr: inbox.ErrContextNotFound},
		{name: "contexto inexistente", cmd: inbound.CreateNextActionCommand{Title: "Llamar", ContextID: "ctx-nope", ProjectID: "proj-1"}, wantErr: inbox.ErrContextNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, _ := newService(f)
			if _, err := svc.CreateNextAction(context.Background(), userA, tt.cmd); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(f.inserted) != 0 {
				t.Fatalf("pedido ajeno guardó %+v", f.inserted)
			}
		})
	}
}

func TestCreateNextActionErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		setup func(f *fakeRepo, ids *fakeIDs)
	}{
		{name: "generar id falla", setup: func(_ *fakeRepo, ids *fakeIDs) { ids.err = errBoom }},
		{name: "guardar falla", setup: func(f *fakeRepo, _ *fakeIDs) { f.fail["InsertNextAction"] = errBoom }},
		{name: "buscar contexto falla", setup: func(f *fakeRepo, _ *fakeIDs) { f.fail["FindContext"] = errBoom }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, ids := newService(f)
			tt.setup(f, ids)
			if _, err := svc.CreateNextAction(context.Background(), userA, inbound.CreateNextActionCommand{Title: "Llamar", ContextID: "ctx-compu", ProjectID: "proj-1"}); !errors.Is(err, errBoom) {
				t.Fatalf("err = %v, want errBoom", err)
			}
		})
	}
}

// La fecha de seguimiento de Delegar también va al inicio del día local: sin zona legible no se guarda la acción (ADR-0014).
func TestCreateNextActionDelegationNeedsUserZone(t *testing.T) {
	t.Parallel()
	f := delegarFixture()
	f.fail["UserTimezone"] = errBoom
	svc, _ := newService(f)
	cmd := inbound.CreateNextActionCommand{Title: "Pedir el informe", ContextID: "ctx-delegar", ProjectID: "proj-1", DelegatedTo: strPtr("Ana"), FollowUpDate: strPtr("2026-12-20")}
	if _, err := svc.CreateNextAction(context.Background(), userA, cmd); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
	if len(f.inserted) != 0 {
		t.Fatalf("sin zona guardó %+v", f.inserted)
	}
}

// El inicio del seguimiento de Delegar que falla sube como error (ADR-0014). No va en paralelo: el seam es global.
func TestCreateNextActionFollowUpStartOfDayError(t *testing.T) {
	failStartOfDay(t, "2026-12-20")
	svc, _ := newService(delegarFixture())
	cmd := inbound.CreateNextActionCommand{Title: "Pedir el informe", ContextID: "ctx-delegar", ProjectID: "proj-1", DelegatedTo: strPtr("Ana"), FollowUpDate: strPtr("2026-12-20")}
	if _, err := svc.CreateNextAction(context.Background(), userA, cmd); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
}

// El alta con contexto Delegar exige persona y fecha, y las guarda recortadas y como fecha sin hora (RN-37). Fuera de Delegar no hay delegación; un contexto ajeno responde not found antes de validar (RN-19).
func TestCreateNextActionDelegation(t *testing.T) {
	t.Parallel()
	dec20 := dayStart("2026-12-20")
	tests := []struct {
		name       string
		contextID  string
		to, follow *string
		want       *inbox.Delegation
		wantErr    error
	}{
		{name: "en Delegar con persona y fecha guarda la delegación recortada", contextID: "ctx-delegar", to: strPtr("  Ana  "), follow: strPtr("2026-12-20"), want: &inbox.Delegation{To: "Ana", FollowUp: dec20}},
		{name: "fuera de Delegar sin campos no delega", contextID: "ctx-rock"},
		{name: "en Delegar sin campos (422)", contextID: "ctx-delegar", wantErr: inbox.ErrDelegatedToRequired},
		{name: "en Delegar sin fecha (422)", contextID: "ctx-delegar", to: strPtr("Ana"), wantErr: inbox.ErrFollowUpDateRequired},
		{name: "en Delegar con persona vacía tras recortar (422)", contextID: "ctx-delegar", to: strPtr("   "), follow: strPtr("2026-12-20"), wantErr: inbox.ErrInvalidDelegatedTo},
		{name: "fuera de Delegar con campos (422)", contextID: "ctx-rock", to: strPtr("Ana"), follow: strPtr("2026-12-20"), wantErr: inbox.ErrDelegationNotAllowed},
		{name: "contexto ajeno con campos responde no encontrado (RN-19)", contextID: "ctx-ajeno", to: strPtr("Ana"), follow: strPtr("2026-12-20"), wantErr: inbox.ErrContextNotFound},
		{name: "contexto ajeno con persona de 201 caracteres responde no encontrado (RN-19)", contextID: "ctx-ajeno", to: strPtr(strings.Repeat("a", 201)), follow: strPtr("2026-12-20"), wantErr: inbox.ErrContextNotFound},
		{name: "contexto ajeno sin persona responde no encontrado (RN-19)", contextID: "ctx-ajeno", follow: strPtr("2026-12-20"), wantErr: inbox.ErrContextNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := delegarFixture()
			svc, _ := newService(f)
			cmd := inbound.CreateNextActionCommand{Title: "Pedir el informe", ContextID: tt.contextID, ProjectID: "proj-1", DelegatedTo: tt.to, FollowUpDate: tt.follow}
			if _, err := svc.CreateNextAction(context.Background(), userA, cmd); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				if len(f.inserted) != 0 {
					t.Fatalf("pedido inválido guardó %+v", f.inserted)
				}
				return
			}
			if len(f.inserted) != 1 || !reflect.DeepEqual(f.inserted[0].Delegation, tt.want) {
				t.Fatalf("delegación guardada = %+v, want %+v", f.inserted, tt.want)
			}
		})
	}
}

// Un proyecto ajeno o inexistente responde 404 aunque el título sea inválido: la propiedad se revisa antes que el título (RN-19).
func TestCreateNextActionProjectBeforeTitle(t *testing.T) {
	t.Parallel()
	for _, projectID := range []string{"proj-ajeno", "proj-nope"} {
		f := fixture()
		svc, _ := newService(f)
		if _, err := svc.CreateNextAction(context.Background(), userA, inbound.CreateNextActionCommand{Title: "", ContextID: "ctx-compu", ProjectID: projectID}); !errors.Is(err, inbox.ErrProjectNotFound) {
			t.Fatalf("proyecto %q: err = %v, want inbox.ErrProjectNotFound", projectID, err)
		}
	}
}

// Un proyecto ajeno o inexistente responde not found antes que la validación de Delegar: la delegación se revisa después del proyecto (RN-19).
func TestCreateNextActionProjectBeforeDelegation(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		projectID  string
		to, follow *string
	}{
		{name: "proyecto ajeno con persona sin fecha", projectID: "proj-ajeno", to: strPtr("Ana")},
		{name: "proyecto ajeno con persona de 201 caracteres", projectID: "proj-ajeno", to: strPtr(strings.Repeat("a", 201)), follow: strPtr("2026-12-20")},
		{name: "proyecto ajeno sin persona", projectID: "proj-ajeno", follow: strPtr("2026-12-20")},
		{name: "proyecto inexistente con fecha mal formada", projectID: "proj-nope", to: strPtr("Ana"), follow: strPtr("20/12/2026")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := delegarFixture()
			svc, _ := newService(f)
			cmd := inbound.CreateNextActionCommand{Title: "Pedir el informe", ContextID: "ctx-delegar", ProjectID: tt.projectID, DelegatedTo: tt.to, FollowUpDate: tt.follow}
			if _, err := svc.CreateNextAction(context.Background(), userA, cmd); !errors.Is(err, inbox.ErrProjectNotFound) {
				t.Fatalf("err = %v, want inbox.ErrProjectNotFound", err)
			}
			if len(f.inserted) != 0 {
				t.Fatalf("pedido ajeno guardó %+v", f.inserted)
			}
		})
	}
}

// CompleteNextAction marca hecha la acción y la devuelve; el instante lo sella el repo.
func TestCompleteNextActionMarksDone(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	got, err := svc.CompleteNextAction(context.Background(), userA, "act-1")
	if err != nil {
		t.Fatalf("CompleteNextAction: %v", err)
	}
	if got.ID != "act-1" || !got.Done {
		t.Fatalf("acción = %+v, want act-1 hecha", got)
	}
	if len(f.completed) != 1 || f.completed[0].userID != userA || f.completed[0].actionID != "act-1" {
		t.Fatalf("llamadas = %+v, want una con usuario A y act-1", f.completed)
	}
}

// Una acción ajena o inexistente es inbox.ErrNextActionNotFound (RN-19).
func TestCompleteNextActionNotFound(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"act-ajena", "act-inexistente"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			svc, _ := newService(fixture())
			if _, err := svc.CompleteNextAction(context.Background(), userA, id); !errors.Is(err, inbox.ErrNextActionNotFound) {
				t.Fatalf("err = %v, want inbox.ErrNextActionNotFound", err)
			}
		})
	}
}

// Un error del repo que no es de no encontrado sube sin confundirse con ErrNextActionNotFound.
func TestCompleteNextActionError(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.fail["CompleteNextAction"] = errBoom
	svc, _ := newService(f)
	_, err := svc.CompleteNextAction(context.Background(), userA, "act-1")
	if !errors.Is(err, errBoom) || errors.Is(err, inbox.ErrNextActionNotFound) {
		t.Fatalf("err = %v, want errBoom y no ErrNextActionNotFound", err)
	}
}

// dueFixture suma a fixture acciones con fecha. Entran a "Para hoy" la vencida y la de hoy; quedan fuera la futura, la de recordatorio, la hecha y la ajena.
func dueFixture() *fakeRepo {
	f := fixture()
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-vencida", UserID: userA, Title: "Vencida", ContextID: "ctx-compu", ActionDate: datePtr("2026-12-05")}, code: "computer"})
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-hoy", UserID: userA, Title: "De hoy", ContextID: "ctx-compu", ActionDate: datePtr("2026-12-08")}, code: "computer"})
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-futura", UserID: userA, Title: "Futura", ContextID: "ctx-compu", ActionDate: datePtr("2026-12-09")}, code: "computer"})
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-recordatorio", UserID: userA, Title: "Recordatorio", ContextID: "ctx-compu", IsReminder: true, ReminderAt: &now, WarnBeforeHours: 24, ActionDate: datePtr("2026-12-05")}, code: "computer"})
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-hecha-con-fecha", UserID: userA, Title: "Hecha", ContextID: "ctx-rock", ActionDate: datePtr("2026-12-05")}, done: true, code: "rock"})
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-ajena-con-fecha", UserID: userB, Title: "Ajena", ContextID: "ctx-ajeno", ActionDate: datePtr("2026-12-05")}, code: "computer"})
	return f
}

// Hoy lista solo las acciones abiertas, propias y con fecha hasta hoy, cada una con su vencimiento (ADR-0011).
func TestTodayListsOnlyDueOwnOpenActions(t *testing.T) {
	t.Parallel()
	svc, _ := newService(dueFixture())
	view, err := svc.Today(context.Background(), userA)
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	if view.Date != "2026-12-08" {
		t.Fatalf("fecha = %q, want 2026-12-08", view.Date)
	}
	var got []string
	for _, a := range view.Actions {
		got = append(got, a.ID+":"+a.DueStatus)
	}
	if want := "act-vencida:overdue,act-hoy:none"; strings.Join(got, ",") != want {
		t.Fatalf("acciones = %v, want %s", got, want)
	}
}

// La fecha de hoy sale de la zona del usuario, no de UTC: a las 02:00 UTC del 9 ya es el 8 en Buenos Aires.
func TestTodayUsesUserTimezoneNotUTC(t *testing.T) {
	t.Parallel()
	svc := NewService(fixture(), &fakeIDs{}, clock.Fake{T: time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)})
	view, err := svc.Today(context.Background(), userA)
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	if view.Date != "2026-12-08" {
		t.Fatalf("fecha = %q, want 2026-12-08", view.Date)
	}
}

// Sin acciones para hoy la vista trae la fecha y la lista vacía.
func TestTodayEmpty(t *testing.T) {
	t.Parallel()
	svc, _ := newService(fixture())
	view, err := svc.Today(context.Background(), userA)
	if err != nil || view.Date != "2026-12-08" || len(view.Actions) != 0 {
		t.Fatalf("Today = %+v, %v; want fecha 2026-12-08 y sin acciones", view, err)
	}
}

// Un error al leer la zona o al listar sube; una zona que no carga también es error y no lista.
func TestTodayErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		setup   func(f *fakeRepo)
		wantErr error // nil: basta con que haya error
	}{
		{name: "leer zona falla", setup: func(f *fakeRepo) { f.fail["UserTimezone"] = errBoom }, wantErr: errBoom},
		{name: "usuario sin zona: ErrNotFound se propaga", setup: func(f *fakeRepo) { delete(f.timezones, userA) }, wantErr: kanban.ErrNotFound},
		{name: "listar falla", setup: func(f *fakeRepo) { f.fail["TodayActions"] = errBoom }, wantErr: errBoom},
		{name: "listar delegadas de En Espera falla", setup: func(f *fakeRepo) { f.fail["DelegatedDue"] = errBoom }, wantErr: errBoom},
		{name: "listar recordatorios de En Espera falla", setup: func(f *fakeRepo) { f.fail["OpenReminders"] = errBoom }, wantErr: errBoom},
		{name: "zona inválida", setup: func(f *fakeRepo) { f.timezones[userA] = "Mars/Olympus" }},
		{name: "zona vacía no es UTC", setup: func(f *fakeRepo) { f.timezones[userA] = "" }},
		{name: "zona Local no es el reloj del servidor", setup: func(f *fakeRepo) { f.timezones[userA] = "Local" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			tt.setup(f)
			svc, _ := newService(f)
			_, err := svc.Today(context.Background(), userA)
			if err == nil || (tt.wantErr != nil && !errors.Is(err, tt.wantErr)) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

// El corte de Para hoy es el inicio de mañana: si ese día no se calcula, Today sube el error (ADR-0014). No va en paralelo: el seam es global.
func TestTodayStartOfTomorrowError(t *testing.T) {
	failStartOfDay(t, "2026-12-09")
	svc, _ := newService(fixture())
	if _, err := svc.Today(context.Background(), userA); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
}

// El inicio del día de un recordatorio que entra en En Espera sube como error. Falla solo el 8, el día de rec-vencido: el corte de mañana (9) sigue bien. No va en paralelo: el seam es global.
func TestTodayWaitingReminderStartOfDayError(t *testing.T) {
	failStartOfDay(t, "2026-12-08")
	svc, _ := newService(remindersFixture())
	if _, err := svc.Today(context.Background(), userA); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
}

// addDelegada suma a f una delegada abierta de userA en el contexto Delegar, con seguimiento followUp (RN-37).
func addDelegada(f *fakeRepo, id string, followUp time.Time) {
	f.addAction(fakeAction{na: inbox.NextAction{ID: id, UserID: userA, Title: id, ContextID: "ctx-delegar", Delegation: &inbox.Delegation{To: "Ana", FollowUp: followUp}}, code: inbox.DelegateContextCode})
}

// addRecordatorio suma a f un recordatorio abierto de userA, con aviso de 24 horas (RN-36).
func addRecordatorio(f *fakeRepo, id string, at time.Time) {
	f.addAction(fakeAction{na: inbox.NextAction{ID: id, UserID: userA, Title: id, ContextID: "ctx-compu", IsReminder: true, ReminderAt: &at, WarnBeforeHours: 24}, code: "computer"})
}

// waitingFixture suma a remindersFixture el contexto Delegar y tres delegadas: una vencida (5 de diciembre), una de hoy (8) y una futura (20).
func waitingFixture() *fakeRepo {
	f := remindersFixture()
	f.addContext(userA, inbox.Context{ID: "ctx-delegar", Code: inbox.DelegateContextCode, Name: "Delegar", IsSystem: true})
	addDelegada(f, "del-vencida", dayStart("2026-12-05"))
	addDelegada(f, "del-hoy", dayStart("2026-12-08"))
	addDelegada(f, "del-futura", dayStart("2026-12-20"))
	return f
}

// En Espera de hoy trae las delegadas con seguimiento hasta hoy (la vencida con badge overdue, la de hoy sin badge) y los recordatorios de hoy o vencidos, también el que todavía no avisa. La futura, el recordatorio de otro día, el hecho y el ajeno no entran (RN-36, RN-37, RN-38).
func TestTodayWaitingListsDueDelegationsAndReminders(t *testing.T) {
	t.Parallel()
	svc, _ := newService(waitingFixture())
	view, err := svc.Today(context.Background(), userA)
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	var got []string
	for _, w := range view.Waiting {
		got = append(got, w.ID+":"+kanban.LocalDate(w.DateKey, ba)+":"+w.DueStatus)
	}
	if want := "del-vencida:2026-12-05:overdue,rec-vencido:2026-12-08:overdue,del-hoy:2026-12-08:none,rec-sin-aviso:2026-12-08:none,rec-proximo:2026-12-08:upcoming"; strings.Join(got, ",") != want {
		t.Fatalf("en espera = %v, want %s", got, want)
	}
}

// Orden de En Espera (RN-38): vencidos primero; dentro de cada grupo, por fecha clave; el mismo día, por hora completa y no por id; y la delegada (sin hora) antes que los recordatorios. Los ids van en orden inverso al de la hora para que el id no alcance. rec-a-noche cae el 8 a las 23:00 de Buenos Aires: su fecha clave es el 8, no el 9 de UTC.
func TestTodayWaitingOrdersOverdueFirstThenDateThenInstant(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.addContext(userA, inbox.Context{ID: "ctx-delegar", Code: inbox.DelegateContextCode, Name: "Delegar", IsSystem: true})
	addDelegada(f, "zdel-vencida", dayStart("2026-12-05"))
	addDelegada(f, "zdel-hoy", dayStart("2026-12-08"))
	addRecordatorio(f, "rec-vencido", now.Add(-time.Hour))
	addRecordatorio(f, "rec-c-temprano", time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC))
	addRecordatorio(f, "rec-b-tarde", time.Date(2026, 12, 8, 17, 0, 0, 0, time.UTC))
	addRecordatorio(f, "rec-a-noche", time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC))
	svc, _ := newService(f)
	view, err := svc.Today(context.Background(), userA)
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	var got []string
	for _, w := range view.Waiting {
		got = append(got, w.ID+":"+kanban.LocalDate(w.DateKey, ba)+":"+w.DueStatus)
	}
	want := "zdel-vencida:2026-12-05:overdue,rec-vencido:2026-12-08:overdue,zdel-hoy:2026-12-08:none,rec-c-temprano:2026-12-08:upcoming,rec-b-tarde:2026-12-08:upcoming,rec-a-noche:2026-12-08:upcoming"
	if strings.Join(got, ",") != want {
		t.Fatalf("en espera = %v, want %s", got, want)
	}
}

// Una delegada con fecha para hoy no va a Para hoy: cada ítem aparece en un solo lugar (RN-38).
func TestTodayExcludesDelegatedActionsFromToday(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.addContext(userA, inbox.Context{ID: "ctx-delegar", Code: inbox.DelegateContextCode, Name: "Delegar", IsSystem: true})
	f.addAction(fakeAction{na: inbox.NextAction{ID: "del-con-fecha", UserID: userA, Title: "Pedir el informe", ContextID: "ctx-delegar", ActionDate: datePtr("2026-12-05"), Delegation: &inbox.Delegation{To: "Ana", FollowUp: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)}}, code: inbox.DelegateContextCode})
	svc, _ := newService(f)
	view, err := svc.Today(context.Background(), userA)
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	if len(view.Actions) != 0 {
		t.Fatalf("Para hoy = %+v, want sin acciones: las del contexto Delegar van a En Espera (RN-38)", view.Actions)
	}
}

// En Espera lleva los campos de la API: la delegada, con persona y fecha de seguimiento y sin hora; el recordatorio, con su hora y sus horas de aviso y sin persona.
func TestTodayWaitingCarriesAPIFields(t *testing.T) {
	t.Parallel()
	svc, _ := newService(waitingFixture())
	view, err := svc.Today(context.Background(), userA)
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	byID := map[string]kanban.WaitingItem{}
	for _, w := range view.Waiting {
		byID[w.ID] = w
	}
	d := byID["del-vencida"]
	if d.Title != "del-vencida" || d.ContextID != "ctx-delegar" || d.Kind != kanban.WaitingDelegated || d.DelegatedTo == nil || *d.DelegatedTo != "Ana" || d.FollowUpDate == nil || kanban.LocalDate(*d.FollowUpDate, ba) != "2026-12-05" || !d.At.IsZero() || d.DueStatus != kanban.DueOverdue {
		t.Fatalf("delegada = %+v", d)
	}
	r := byID["rec-vencido"]
	if r.Title != "rec-vencido" || r.ContextID != "ctx-compu" || r.Kind != kanban.WaitingReminder || r.DelegatedTo != nil || r.FollowUpDate != nil || !r.At.Equal(now.Add(-time.Hour)) || r.WarnBeforeHours != 24 {
		t.Fatalf("recordatorio = %+v", r)
	}
}

// sinDelegacionRepo suma a DelegatedDue una fila sin Delegation. La base no la devuelve (migración 00009): es el caso que cubre el guard de waiting.
type sinDelegacionRepo struct{ *fakeRepo }

func (r sinDelegacionRepo) DelegatedDue(ctx context.Context, userID string, before time.Time) ([]inbox.NextAction, error) {
	rows, err := r.fakeRepo.DelegatedDue(ctx, userID, before)
	return append([]inbox.NextAction{{ID: "del-rota", UserID: userID, Title: "Rota", ContextID: "ctx-delegar"}}, rows...), err
}

// Una delegada sin Delegation no entra a En Espera y no tumba Para hoy: sin persona ni fecha no hay ítem que mostrar.
func TestTodayWaitingSkipsDelegationWithoutFields(t *testing.T) {
	t.Parallel()
	svc := NewService(sinDelegacionRepo{waitingFixture()}, &fakeIDs{}, clock.Fake{T: now})
	view, err := svc.Today(context.Background(), userA)
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	var got []string
	for _, w := range view.Waiting {
		got = append(got, w.ID)
	}
	if want := "del-vencida,rec-vencido,del-hoy,rec-sin-aviso,rec-proximo"; strings.Join(got, ",") != want {
		t.Fatalf("en espera = %v, want %s", got, want)
	}
}

// El corte de Para hoy y de En Espera es el inicio de mañana en la zona del usuario: a las 23:00 del 8 en Buenos Aires (02:00 UTC del 9) lo del 8 entra y lo del 9 todavía no (ADR-0014).
func TestTodayBoundaryIsStartOfTomorrowInUserZone(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-hoy", UserID: userA, Title: "De hoy", ContextID: "ctx-compu", ActionDate: datePtr("2026-12-08")}, code: "computer"})
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-manana", UserID: userA, Title: "De mañana", ContextID: "ctx-compu", ActionDate: datePtr("2026-12-09")}, code: "computer"})
	addDelegada(f, "del-hoy", dayStart("2026-12-08"))
	addDelegada(f, "del-manana", dayStart("2026-12-09"))
	svc := NewService(f, &fakeIDs{}, clock.Fake{T: time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC)})
	view, err := svc.Today(context.Background(), userA)
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	var actions, waiting []string
	for _, a := range view.Actions {
		actions = append(actions, a.ID)
	}
	for _, w := range view.Waiting {
		if w.Kind == kanban.WaitingDelegated { // las acciones de la semana (week) también están en En Espera: acá se mira el corte de las delegadas
			waiting = append(waiting, w.ID)
		}
	}
	if strings.Join(actions, ",") != "act-hoy" || strings.Join(waiting, ",") != "del-hoy" {
		t.Fatalf("para hoy = %v, en espera = %v; want act-hoy y del-hoy", actions, waiting)
	}
}

// Santiago salta de 00:00 a 01:00 el 6/9/2026: a las 00:30 del 5 el corte sigue siendo el inicio del 6, no el de hoy: sumarle un día a la hora local (AddDate) da las 00:30 del 6, que no existe, y cae en el 5.
func TestTodayBoundaryWithMidnightGapInUserZone(t *testing.T) {
	t.Parallel()
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	startOf := func(day string) *time.Time {
		s, err := kanban.StartOfDay(day, loc)
		if err != nil {
			t.Fatal(err)
		}
		return &s
	}
	f := fixture()
	f.timezones[userA] = "America/Santiago"
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-hoy", UserID: userA, Title: "De hoy", ContextID: "ctx-compu", ActionDate: startOf("2026-09-05")}, code: "computer"})
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-manana", UserID: userA, Title: "De mañana", ContextID: "ctx-compu", ActionDate: startOf("2026-09-06")}, code: "computer"})
	svc := NewService(f, &fakeIDs{}, clock.Fake{T: time.Date(2026, 9, 5, 0, 30, 0, 0, loc)})
	view, err := svc.Today(context.Background(), userA)
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	if len(view.Actions) != 1 || view.Actions[0].ID != "act-hoy" {
		t.Fatalf("acciones = %+v, want solo act-hoy", view.Actions)
	}
}

// Marcar para hoy fija la fecha local del usuario y no toca el contexto.
func TestUpdateNextActionTodaySetsLocalDate(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	yes := true
	if err := svc.UpdateNextAction(context.Background(), userA, "act-1", inbound.UpdateInput{Today: &yes}); err != nil {
		t.Fatalf("UpdateNextAction: %v", err)
	}
	if len(f.dateSets) != 1 || f.dateSets[0].userID != userA || f.dateSets[0].actionID != "act-1" || f.dateSets[0].date == nil || !f.dateSets[0].date.Equal(dayStart("2026-12-08")) {
		t.Fatalf("fecha guardada = %+v, want 2026-12-08 en act-1", f.dateSets)
	}
	if len(f.moves) != 0 {
		t.Fatalf("movió el contexto: %+v", f.moves)
	}
}

// Quitar de hoy manda fecha nula al repo.
func TestUpdateNextActionTodayFalseClearsDate(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	no := false
	if err := svc.UpdateNextAction(context.Background(), userA, "act-1", inbound.UpdateInput{Today: &no}); err != nil {
		t.Fatalf("UpdateNextAction: %v", err)
	}
	if len(f.dateSets) != 1 || f.dateSets[0].date != nil {
		t.Fatalf("fecha guardada = %+v, want nil en act-1", f.dateSets)
	}
}

// Un recordatorio no va a hoy, pero quitarlo de hoy siempre se permite: el repo no lo rechaza.
func TestUpdateNextActionTodayFalseAllowedOnReminder(t *testing.T) {
	t.Parallel()
	f := dueFixture()
	svc, _ := newService(f)
	no := false
	if err := svc.UpdateNextAction(context.Background(), userA, "act-recordatorio", inbound.UpdateInput{Today: &no}); err != nil {
		t.Fatalf("UpdateNextAction: %v", err)
	}
	if len(f.dateSets) != 1 || f.dateSets[0].date != nil {
		t.Fatalf("fecha guardada = %+v, want nil en act-recordatorio", f.dateSets)
	}
}

// Acción ajena, inexistente, hecha o recordatorio: el repo responde su error y no escribe (RN-19).
func TestUpdateNextActionTodayRejectsWithoutWriting(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		actionID string
		wantErr  error
	}{
		{name: "acción ajena responde no encontrado (RN-19)", actionID: "act-ajena-con-fecha", wantErr: kanban.ErrNotFound},
		{name: "acción inexistente", actionID: "nope", wantErr: kanban.ErrNotFound},
		{name: "acción hecha (409)", actionID: "act-2", wantErr: kanban.ErrAlreadyDone},
		{name: "recordatorio no va a hoy (422)", actionID: "act-recordatorio", wantErr: kanban.ErrReminderNotTodayable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := dueFixture()
			svc, _ := newService(f)
			yes := true
			if err := svc.UpdateNextAction(context.Background(), userA, tt.actionID, inbound.UpdateInput{Today: &yes}); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(f.dateSets) != 0 {
				t.Fatalf("rechazado pero escribió: %+v", f.dateSets)
			}
		})
	}
}

// Hay que mandar exactamente un campo: ninguno o los dos responde validación antes de tocar el repo.
func TestUpdateNextActionNeedsExactlyOneField(t *testing.T) {
	t.Parallel()
	yes, ctxID := true, "ctx-rock"
	rem := &inbound.ReminderInput{ReminderAt: now, WarnBeforeHours: 24}
	tests := []struct {
		name string
		in   inbound.UpdateInput
	}{
		{name: "pedido vacío", in: inbound.UpdateInput{}},
		{name: "contexto y hoy juntos", in: inbound.UpdateInput{ContextID: &ctxID, Today: &yes}},
		{name: "contexto y recordatorio juntos", in: inbound.UpdateInput{ContextID: &ctxID, Reminder: rem}},
		{name: "hoy y recordatorio juntos", in: inbound.UpdateInput{Today: &yes, Reminder: rem}},
		{name: "los tres juntos", in: inbound.UpdateInput{ContextID: &ctxID, Today: &yes, Reminder: rem}},
		{name: "hoy y mañana juntos", in: inbound.UpdateInput{Today: &yes, Tomorrow: &yes}},
		{name: "contexto y mañana juntos", in: inbound.UpdateInput{ContextID: &ctxID, Tomorrow: &yes}},
		{name: "mañana y recordatorio juntos", in: inbound.UpdateInput{Tomorrow: &yes, Reminder: rem}},
		{name: "mañana y algún día juntos", in: inbound.UpdateInput{Tomorrow: &yes, Someday: &yes}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			f.fail["MoveAction"] = errBoom // si se llamara, el error sería otro
			f.fail["SetActionDay"] = errBoom
			f.fail["RescheduleReminder"] = errBoom
			svc, _ := newService(f)
			if err := svc.UpdateNextAction(context.Background(), userA, "act-1", tt.in); !errors.Is(err, kanban.ErrInvalidUpdate) {
				t.Fatalf("err = %v, want ErrInvalidUpdate", err)
			}
		})
	}
}

// Solo el contexto va al movimiento de siempre y no fija fecha (regresión de MoveAction).
func TestUpdateNextActionMovesContext(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	ctxID := "ctx-rock"
	if err := svc.UpdateNextAction(context.Background(), userA, "act-1", inbound.UpdateInput{ContextID: &ctxID}); err != nil {
		t.Fatalf("UpdateNextAction: %v", err)
	}
	if len(f.moves) != 1 || f.moves[0] != (move{userID: userA, actionID: "act-1", contextID: "ctx-rock"}) || len(f.dateSets) != 0 {
		t.Fatalf("moves = %+v, dateSets = %+v; want un movimiento a ctx-rock y ninguna fecha", f.moves, f.dateSets)
	}
}

// Un error al leer la zona, una zona que no carga o al fijar la fecha sube sin escribir.
func TestUpdateNextActionTodayErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		setup   func(f *fakeRepo)
		wantErr error // nil: basta con que haya error
	}{
		{name: "leer zona falla", setup: func(f *fakeRepo) { f.fail["UserTimezone"] = errBoom }, wantErr: errBoom},
		{name: "zona inválida", setup: func(f *fakeRepo) { f.timezones[userA] = "Mars/Olympus" }},
		{name: "fijar fecha falla", setup: func(f *fakeRepo) { f.fail["SetActionDay"] = errBoom }, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			tt.setup(f)
			svc, _ := newService(f)
			yes := true
			err := svc.UpdateNextAction(context.Background(), userA, "act-1", inbound.UpdateInput{Today: &yes})
			if err == nil || (tt.wantErr != nil && !errors.Is(err, tt.wantErr)) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(f.dateSets) != 0 {
				t.Fatalf("falló pero escribió: %+v", f.dateSets)
			}
		})
	}
}

// Un fallo al calcular el inicio de hoy sube como error (ADR-0014). No va en paralelo: el seam es global.
func TestUpdateNextActionTodayStartOfDayError(t *testing.T) {
	failStartOfDay(t, "2026-12-08")
	svc, _ := newService(fixture())
	yes := true
	if err := svc.UpdateNextAction(context.Background(), userA, "act-1", inbound.UpdateInput{Today: &yes}); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
}

// Marcar para mañana fija el inicio del día siguiente en la zona del usuario, suma la acción al plan de mañana (RN-54) y no toca el contexto ni el plan de hoy.
func TestUpdateNextActionTomorrowSetsLocalDate(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	yes := true
	if err := svc.UpdateNextAction(context.Background(), userA, "act-1", inbound.UpdateInput{Tomorrow: &yes}); err != nil {
		t.Fatalf("UpdateNextAction: %v", err)
	}
	if len(f.dateSets) != 1 || f.dateSets[0].userID != userA || f.dateSets[0].actionID != "act-1" || f.dateSets[0].date == nil || !f.dateSets[0].date.Equal(dayStart("2026-12-09")) {
		t.Fatalf("fecha guardada = %+v, want 2026-12-09 en act-1", f.dateSets)
	}
	if len(f.moves) != 0 {
		t.Fatalf("movió el contexto: %+v", f.moves)
	}
}

// Quitar de mañana manda fecha nula al repo, también en un recordatorio: quitar la fecha siempre se permite.
func TestUpdateNextActionTomorrowFalseClearsDate(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"act-1", "act-recordatorio"} {
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			f := dueFixture()
			svc, _ := newService(f)
			no := false
			if err := svc.UpdateNextAction(context.Background(), userA, id, inbound.UpdateInput{Tomorrow: &no}); err != nil {
				t.Fatalf("UpdateNextAction: %v", err)
			}
			if len(f.dateSets) != 1 || f.dateSets[0].date != nil {
				t.Fatalf("fecha guardada = %+v, want nil en %s", f.dateSets, id)
			}
		})
	}
}

// Acción ajena, inexistente, hecha o recordatorio: el repo responde su error y no escribe (RN-19), igual que con today.
func TestUpdateNextActionTomorrowRejectsWithoutWriting(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		actionID string
		wantErr  error
	}{
		{name: "acción ajena responde no encontrado (RN-19)", actionID: "act-ajena-con-fecha", wantErr: kanban.ErrNotFound},
		{name: "acción hecha (409)", actionID: "act-2", wantErr: kanban.ErrAlreadyDone},
		{name: "recordatorio no va a mañana (422)", actionID: "act-recordatorio", wantErr: kanban.ErrReminderNotTodayable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := dueFixture()
			svc, _ := newService(f)
			yes := true
			if err := svc.UpdateNextAction(context.Background(), userA, tt.actionID, inbound.UpdateInput{Tomorrow: &yes}); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(f.dateSets) != 0 {
				t.Fatalf("rechazado pero escribió: %+v", f.dateSets)
			}
		})
	}
}

// Un error al leer la zona, una zona que no carga o al fijar la fecha sube sin escribir.
func TestUpdateNextActionTomorrowErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		setup   func(f *fakeRepo)
		wantErr error // nil: basta con que haya error
	}{
		{name: "leer zona falla", setup: func(f *fakeRepo) { f.fail["UserTimezone"] = errBoom }, wantErr: errBoom},
		{name: "zona inválida", setup: func(f *fakeRepo) { f.timezones[userA] = "Mars/Olympus" }},
		{name: "fijar fecha falla", setup: func(f *fakeRepo) { f.fail["SetActionDay"] = errBoom }, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			tt.setup(f)
			svc, _ := newService(f)
			yes := true
			err := svc.UpdateNextAction(context.Background(), userA, "act-1", inbound.UpdateInput{Tomorrow: &yes})
			if err == nil || (tt.wantErr != nil && !errors.Is(err, tt.wantErr)) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(f.dateSets) != 0 {
				t.Fatalf("falló pero escribió: %+v", f.dateSets)
			}
		})
	}
}

// Un fallo al calcular el inicio de mañana sube como error (ADR-0014). No va en paralelo: el seam es global.
func TestUpdateNextActionTomorrowStartOfDayError(t *testing.T) {
	failStartOfDay(t, "2026-12-09")
	svc, _ := newService(fixture())
	yes := true
	if err := svc.UpdateNextAction(context.Background(), userA, "act-1", inbound.UpdateInput{Tomorrow: &yes}); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
}

// remindersFixture suma a fixture recordatorios en desorden: uno vencido, uno próximo, dos sin aviso todavía (el de las 14:00 no avisa: 0 horas), uno hecho y uno ajeno. now es el 8 a las 12:00 UTC.
func remindersFixture() *fakeRepo {
	f := fixture()
	rem := func(id, user string, at time.Time, warn int, done bool) {
		f.addAction(fakeAction{na: inbox.NextAction{ID: id, UserID: user, Title: id, ContextID: "ctx-compu", SegmentID: "seg-trabajo", IsReminder: true, ReminderAt: &at, WarnBeforeHours: warn}, done: done, code: "computer"})
	}
	rem("rec-lejos", userA, now.Add(48*time.Hour), 24, false)
	rem("rec-sin-aviso", userA, now.Add(2*time.Hour), 0, false)
	rem("rec-proximo", userA, now.Add(5*time.Hour), 24, false)
	rem("rec-vencido", userA, now.Add(-time.Hour), 24, false)
	rem("rec-hecho", userA, now.Add(-time.Hour), 24, true)
	rem("rec-ajeno", userB, now.Add(-time.Hour), 24, false)
	return f
}

// Lista solo los recordatorios abiertos y propios: vencidos, próximos y el resto; dentro de cada grupo, por fecha (RN-36).
func TestRemindersOrdersByDueStatusThenDate(t *testing.T) {
	t.Parallel()
	svc, _ := newService(remindersFixture())
	got, err := svc.Reminders(context.Background(), userA)
	if err != nil {
		t.Fatalf("Reminders: %v", err)
	}
	var ids []string
	for _, r := range got {
		ids = append(ids, r.ID+":"+r.DueStatus)
	}
	if want := "rec-vencido:overdue,rec-proximo:upcoming,rec-sin-aviso:none,rec-lejos:none"; strings.Join(ids, ",") != want {
		t.Fatalf("recordatorios = %v, want %s", ids, want)
	}
}

// Sin recordatorios la lista viene vacía, sin error.
func TestRemindersEmpty(t *testing.T) {
	t.Parallel()
	svc, _ := newService(fixture())
	got, err := svc.Reminders(context.Background(), userA)
	if err != nil || len(got) != 0 {
		t.Fatalf("Reminders = %+v, %v; want vacía", got, err)
	}
}

func TestRemindersError(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.fail["OpenReminders"] = errBoom
	svc, _ := newService(f)
	if _, err := svc.Reminders(context.Background(), userA); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
}

// Cuenta solo los vencidos y los próximos abiertos y propios; el resto, el hecho y el ajeno no suman (RN-62).
func TestReminderCountsOverdueAndUpcomingOwnOpen(t *testing.T) {
	t.Parallel()
	svc, _ := newService(remindersFixture())
	got, err := svc.ReminderCounts(context.Background(), userA)
	if err != nil {
		t.Fatalf("ReminderCounts: %v", err)
	}
	if want := (kanban.ReminderCounts{Overdue: 1, Upcoming: 1}); got != want {
		t.Fatalf("ReminderCounts = %+v, want %+v", got, want)
	}
}

// Sin recordatorios, los dos conteos van en cero, sin error.
func TestReminderCountsEmpty(t *testing.T) {
	t.Parallel()
	svc, _ := newService(fixture())
	got, err := svc.ReminderCounts(context.Background(), userA)
	if err != nil || got != (kanban.ReminderCounts{}) {
		t.Fatalf("ReminderCounts = %+v, %v; want cero", got, err)
	}
}

func TestReminderCountsError(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.fail["OpenReminders"] = errBoom
	svc, _ := newService(f)
	if _, err := svc.ReminderCounts(context.Background(), userA); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
}

// Reprogramar manda el nuevo instante y las horas al repo, sin mover ni fijar fecha. Un instante pasado se acepta (RN-36).
func TestUpdateNextActionReschedulesReminder(t *testing.T) {
	t.Parallel()
	f := remindersFixture()
	svc, _ := newService(f)
	past := now.Add(-72 * time.Hour)
	in := inbound.UpdateInput{Reminder: &inbound.ReminderInput{ReminderAt: past, WarnBeforeHours: 6}}
	if err := svc.UpdateNextAction(context.Background(), userA, "rec-proximo", in); err != nil {
		t.Fatalf("UpdateNextAction: %v", err)
	}
	want := rescheduleCall{userID: userA, actionID: "rec-proximo", reminderAt: past, warnBeforeHours: 6}
	if len(f.reschedules) != 1 || f.reschedules[0] != want || len(f.moves) != 0 || len(f.dateSets) != 0 {
		t.Fatalf("reschedules = %+v, moves = %+v, dateSets = %+v; want solo %+v", f.reschedules, f.moves, f.dateSets, want)
	}
}

// Horas de aviso fuera de rango se rechazan antes del repo; ajena, inexistente, hecha o no recordatorio las rechaza el repo. Ninguna escribe (RN-19).
func TestUpdateNextActionRescheduleRejectsWithoutWriting(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		actionID string
		warn     int
		wantErr  error
	}{
		{name: "aviso negativo", actionID: "rec-proximo", warn: -1, wantErr: kanban.ErrInvalidWarnBeforeHours},
		{name: "aviso de más de 720 horas", actionID: "rec-proximo", warn: 721, wantErr: kanban.ErrInvalidWarnBeforeHours},
		{name: "recordatorio ajeno responde no encontrado (RN-19)", actionID: "rec-ajeno", warn: 24, wantErr: kanban.ErrNotFound},
		{name: "acción inexistente", actionID: "nope", warn: 24, wantErr: kanban.ErrNotFound},
		{name: "recordatorio hecho (409)", actionID: "rec-hecho", warn: 24, wantErr: kanban.ErrAlreadyDone},
		{name: "acción que no es recordatorio (422)", actionID: "act-1", warn: 24, wantErr: kanban.ErrNotAReminder},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := remindersFixture()
			svc, _ := newService(f)
			in := inbound.UpdateInput{Reminder: &inbound.ReminderInput{ReminderAt: now, WarnBeforeHours: tt.warn}}
			if err := svc.UpdateNextAction(context.Background(), userA, tt.actionID, in); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(f.reschedules) != 0 {
				t.Fatalf("rechazado pero escribió: %+v", f.reschedules)
			}
		})
	}
}

func TestUpdateNextActionRescheduleError(t *testing.T) {
	t.Parallel()
	f := remindersFixture()
	f.fail["RescheduleReminder"] = errBoom
	svc, _ := newService(f)
	in := inbound.UpdateInput{Reminder: &inbound.ReminderInput{ReminderAt: now, WarnBeforeHours: 24}}
	if err := svc.UpdateNextAction(context.Background(), userA, "rec-proximo", in); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
}

// strPtr devuelve un puntero al texto, para los campos opcionales del pedido.
func strPtr(s string) *string { return &s }

func intPtr(n int) *int { return &n }

// delegarFixture suma a fixture el contexto Delegar del usuario, una acción abierta en él y un recordatorio en él (RN-37).
func delegarFixture() *fakeRepo {
	f := fixture()
	f.addContext(userA, inbox.Context{ID: "ctx-delegar", Code: inbox.DelegateContextCode, Name: "Delegar", IsSystem: true})
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-delegada", UserID: userA, Title: "Pedir el informe", ContextID: "ctx-delegar"}, code: inbox.DelegateContextCode})
	f.addAction(fakeAction{na: inbox.NextAction{ID: "rec-delegar", UserID: userA, Title: "Llamar", ContextID: "ctx-delegar", IsReminder: true, ReminderAt: &now, WarnBeforeHours: 24}, code: inbox.DelegateContextCode})
	return f
}

// Los campos de Delegar siguen al contexto de destino (RN-37): en Delegar con persona y fecha el repo recibe la delegación, con la persona recortada; en los demás casos recibe nil y la base borra o no guarda nada.
func TestUpdateNextActionDelegationOnMove(t *testing.T) {
	t.Parallel()
	dec20 := dayStart("2026-12-20")
	jan5 := dayStart("2027-01-05")
	tests := []struct {
		name       string
		actionID   string
		ctxID      string
		to, follow *string
		want       *inbox.Delegation
	}{
		{name: "a Delegar con persona y fecha guarda las dos", actionID: "act-1", ctxID: "ctx-delegar", to: strPtr("  Ana  "), follow: strPtr("2026-12-20"), want: &inbox.Delegation{To: "Ana", FollowUp: dec20}},
		{name: "de Delegar a Delegar con las dos reemplaza", actionID: "act-delegada", ctxID: "ctx-delegar", to: strPtr("Luis"), follow: strPtr("2027-01-05"), want: &inbox.Delegation{To: "Luis", FollowUp: jan5}},
		{name: "de Delegar a otro contexto sin campos borra la delegación", actionID: "act-delegada", ctxID: "ctx-compu"},
		{name: "fuera de Delegar sin campos no delega", actionID: "act-1", ctxID: "ctx-rock"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := delegarFixture()
			svc, _ := newService(f)
			in := inbound.UpdateInput{ContextID: &tt.ctxID, DelegatedTo: tt.to, FollowUpDate: tt.follow}
			if err := svc.UpdateNextAction(context.Background(), userA, tt.actionID, in); err != nil {
				t.Fatalf("UpdateNextAction: %v", err)
			}
			if len(f.moves) != 1 || !reflect.DeepEqual(f.moves[0].delegation, tt.want) {
				t.Fatalf("moves = %+v, want una delegación %+v", f.moves, tt.want)
			}
		})
	}
}

// Al pasar a Delegar, la fecha de seguimiento va al inicio del día local: sin zona legible no se mueve la acción (ADR-0014).
func TestUpdateNextActionDelegationMoveNeedsUserZone(t *testing.T) {
	t.Parallel()
	f := delegarFixture()
	f.fail["UserTimezone"] = errBoom
	svc, _ := newService(f)
	ctxID := "ctx-delegar"
	in := inbound.UpdateInput{ContextID: &ctxID, DelegatedTo: strPtr("Ana"), FollowUpDate: strPtr("2026-12-20")}
	if err := svc.UpdateNextAction(context.Background(), userA, "act-1", in); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
	if len(f.moves) != 0 {
		t.Fatalf("sin zona movió: %+v", f.moves)
	}
}

// Lo que no cumple RN-37 responde su error de dominio y no escribe. La ajena responde 404 antes de validar (RN-19).
func TestUpdateNextActionDelegationRejectsWithoutWriting(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		actionID   string
		ctxID      string
		to, follow *string
		wantErr    error
	}{
		{name: "a Delegar sin campos (422)", actionID: "act-1", ctxID: "ctx-delegar", wantErr: inbox.ErrDelegatedToRequired},
		{name: "a Delegar sin fecha (422)", actionID: "act-1", ctxID: "ctx-delegar", to: strPtr("Ana"), wantErr: inbox.ErrFollowUpDateRequired},
		{name: "a Delegar sin persona (422)", actionID: "act-1", ctxID: "ctx-delegar", follow: strPtr("2026-12-20"), wantErr: inbox.ErrDelegatedToRequired},
		{name: "de Delegar a Delegar sin campos (422)", actionID: "act-delegada", ctxID: "ctx-delegar", wantErr: inbox.ErrDelegatedToRequired},
		{name: "persona de 201 caracteres (422)", actionID: "act-1", ctxID: "ctx-delegar", to: strPtr(strings.Repeat("a", 201)), follow: strPtr("2026-12-20"), wantErr: inbox.ErrInvalidDelegatedTo},
		{name: "fecha con otro formato (422)", actionID: "act-1", ctxID: "ctx-delegar", to: strPtr("Ana"), follow: strPtr("20/12/2026"), wantErr: inbox.ErrInvalidFollowUpDate},
		{name: "campos fuera de Delegar (422)", actionID: "act-1", ctxID: "ctx-rock", to: strPtr("Ana"), follow: strPtr("2026-12-20"), wantErr: inbox.ErrDelegationNotAllowed},
		{name: "recordatorio en Delegar con campos (422)", actionID: "rec-delegar", ctxID: "ctx-delegar", to: strPtr("Ana"), follow: strPtr("2026-12-20"), wantErr: inbox.ErrReminderNotDelegable},
		{name: "recordatorio en Delegar sin campos (422)", actionID: "rec-delegar", ctxID: "ctx-delegar", wantErr: inbox.ErrReminderNotDelegable},
		{name: "acción ajena responde no encontrado (RN-19)", actionID: "act-ajena", ctxID: "ctx-delegar", to: strPtr("Ana"), follow: strPtr("2026-12-20"), wantErr: kanban.ErrNotFound},
		// La ajena responde 404 antes de validar: la persona sola no llega a ErrDelegatedToRequired.
		{name: "acción ajena con campos de Delegar incompletos responde no encontrado (RN-19)", actionID: "act-ajena", ctxID: "ctx-delegar", to: strPtr("Ana"), wantErr: kanban.ErrNotFound},
		{name: "acción ajena con persona de 201 caracteres responde no encontrado (RN-19)", actionID: "act-ajena", ctxID: "ctx-delegar", to: strPtr(strings.Repeat("a", 201)), follow: strPtr("2026-12-20"), wantErr: kanban.ErrNotFound},
		{name: "contexto ajeno con persona de 201 caracteres responde no encontrado (RN-19)", actionID: "act-1", ctxID: "ctx-ajeno", to: strPtr(strings.Repeat("a", 201)), follow: strPtr("2026-12-20"), wantErr: kanban.ErrNotFound},
		{name: "contexto ajeno sin persona responde no encontrado (RN-19)", actionID: "act-1", ctxID: "ctx-ajeno", follow: strPtr("2026-12-20"), wantErr: kanban.ErrNotFound},
		// La delegación se valida antes que el 409: un pedido mal armado no se contesta según el estado de la acción.
		{name: "acción hecha con campos de Delegar incompletos (422 antes que 409)", actionID: "act-2", ctxID: "ctx-delegar", wantErr: inbox.ErrDelegatedToRequired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := delegarFixture()
			svc, _ := newService(f)
			in := inbound.UpdateInput{ContextID: &tt.ctxID, DelegatedTo: tt.to, FollowUpDate: tt.follow}
			if err := svc.UpdateNextAction(context.Background(), userA, tt.actionID, in); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(f.moves) != 0 {
				t.Fatalf("rechazado pero movió: %+v", f.moves)
			}
		})
	}
}

// Los campos de Delegar sin context_id, o junto con today o reminder, responden kanban.ErrInvalidUpdate sin escribir: no cuentan como el campo principal.
func TestUpdateNextActionDelegationNeedsContextID(t *testing.T) {
	t.Parallel()
	yes := true
	rem := &inbound.ReminderInput{ReminderAt: now, WarnBeforeHours: 24}
	tests := []struct {
		name string
		in   inbound.UpdateInput
	}{
		{name: "solo campos de Delegar", in: inbound.UpdateInput{DelegatedTo: strPtr("Ana"), FollowUpDate: strPtr("2026-12-20")}},
		{name: "campos de Delegar con hoy", in: inbound.UpdateInput{Today: &yes, DelegatedTo: strPtr("Ana"), FollowUpDate: strPtr("2026-12-20")}},
		{name: "campos de Delegar con recordatorio", in: inbound.UpdateInput{Reminder: rem, DelegatedTo: strPtr("Ana"), FollowUpDate: strPtr("2026-12-20")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := delegarFixture()
			svc, _ := newService(f)
			if err := svc.UpdateNextAction(context.Background(), userA, "act-1", tt.in); !errors.Is(err, kanban.ErrInvalidUpdate) {
				t.Fatalf("err = %v, want ErrInvalidUpdate", err)
			}
			if len(f.moves) != 0 || len(f.dateSets) != 0 || len(f.reschedules) != 0 {
				t.Fatalf("rechazado pero escribió: moves = %+v, dateSets = %+v, reschedules = %+v", f.moves, f.dateSets, f.reschedules)
			}
		})
	}
}

// Marcar Algún día (RN-45) y reactivar solo cambian la marca: la fecha de la acción queda como estaba.
func TestUpdateNextActionSomeday(t *testing.T) {
	t.Parallel()
	for _, value := range []bool{true, false} {
		f := dueFixture()
		svc, _ := newService(f)
		if err := svc.UpdateNextAction(context.Background(), userA, "act-hoy", inbound.UpdateInput{Someday: &value}); err != nil {
			t.Fatalf("UpdateNextAction someday=%v: %v", value, err)
		}
		if want := []somedayCall{{userID: userA, actionID: "act-hoy", someday: value}}; !reflect.DeepEqual(f.somedaySets, want) {
			t.Fatalf("llamadas = %+v, want %+v", f.somedaySets, want)
		}
		if len(f.dateSets) != 0 || len(f.moves) != 0 {
			t.Fatalf("tocó fecha o contexto: %+v %+v", f.dateSets, f.moves)
		}
		for _, a := range f.actions {
			if a.na.ID == "act-hoy" && (a.na.Someday != value || a.na.ActionDate == nil) {
				t.Fatalf("act-hoy = %+v, want someday=%v y fecha intacta", a.na, value)
			}
		}
	}
}

// Lo ajeno o inexistente es ErrNotFound (RN-19), lo hecho ErrAlreadyDone, y un error del repo sube envuelto.
func TestUpdateNextActionSomedayErrors(t *testing.T) {
	t.Parallel()
	yes := true
	tests := []struct {
		name    string
		id      string
		fail    error
		wantErr error
	}{
		{name: "inexistente", id: "no-existe", wantErr: kanban.ErrNotFound},
		{name: "de otro usuario", id: "act-ajena", wantErr: kanban.ErrNotFound},
		{name: "hecha", id: "act-2", wantErr: kanban.ErrAlreadyDone},
		{name: "el repo falla", id: "act-1", fail: errBoom, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			if tt.fail != nil {
				f.fail["SetSomeday"] = tt.fail
			}
			svc, _ := newService(f)
			if err := svc.UpdateNextAction(context.Background(), userA, tt.id, inbound.UpdateInput{Someday: &yes}); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(f.somedaySets) != 0 {
				t.Fatalf("rechazado pero escribió: %+v", f.somedaySets)
			}
		})
	}
}

// someday es exclusivo: junto con otro campo, o con la delegación sola, responde validación antes de tocar el repo.
func TestUpdateNextActionSomedayIsExclusive(t *testing.T) {
	t.Parallel()
	yes, ctxID, to := true, "ctx-rock", "Ana"
	rem := &inbound.ReminderInput{ReminderAt: now, WarnBeforeHours: 24}
	tests := []struct {
		name string
		in   inbound.UpdateInput
	}{
		{name: "con contexto", in: inbound.UpdateInput{Someday: &yes, ContextID: &ctxID}},
		{name: "con hoy", in: inbound.UpdateInput{Someday: &yes, Today: &yes}},
		{name: "con recordatorio", in: inbound.UpdateInput{Someday: &yes, Reminder: rem}},
		{name: "con persona de Delegar", in: inbound.UpdateInput{Someday: &yes, DelegatedTo: &to}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			f.fail["SetSomeday"] = errBoom // si se llamara, el error sería otro
			svc, _ := newService(f)
			if err := svc.UpdateNextAction(context.Background(), userA, "act-1", tt.in); !errors.Is(err, kanban.ErrInvalidUpdate) {
				t.Fatalf("err = %v, want ErrInvalidUpdate", err)
			}
		})
	}
}

// Someday lista solo las abiertas del usuario en Algún día.
func TestSomeday(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-algun-dia", UserID: userA, Title: "Piano", ContextID: "ctx-compu", Someday: true}, code: "computer"})
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-algun-dia-hecha", UserID: userA, Title: "Hecha", ContextID: "ctx-compu", Someday: true}, done: true, code: "computer"})
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-algun-dia-ajena", UserID: userB, Title: "Ajena", ContextID: "ctx-ajeno", Someday: true}, code: "computer"})
	svc, _ := newService(f)
	got, err := svc.Someday(context.Background(), userA)
	if err != nil {
		t.Fatalf("Someday: %v", err)
	}
	if len(got) != 1 || got[0].ID != "act-algun-dia" {
		t.Fatalf("Someday = %+v, want solo act-algun-dia", got)
	}
}

func TestSomedayError(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.fail["OpenSomeday"] = errBoom
	svc, _ := newService(f)
	if _, err := svc.Someday(context.Background(), userA); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
}

// addFechada suma a f una acción abierta de userA con fecha día day (AAAA-MM-DD) en Buenos Aires, en el contexto code.
func addFechada(f *fakeRepo, id, day, code string) {
	f.addAction(fakeAction{na: inbox.NextAction{ID: id, UserID: userA, Title: id, ContextID: "ctx-" + code, ActionDate: datePtr(day)}, code: code})
}

// scheduledFixture arma las acciones con fecha de En Espera para hoy martes 2026-12-08 (semana del 7 al 13): estancadas del 1 y del 5 (3 días), el domingo 6 (2 días, de la semana pasada), el lunes 7 (vencida de esta semana), hoy, el domingo 13 y el lunes 14 (semana siguiente: no entra).
func scheduledFixture() *fakeRepo {
	f := fixture()
	for id, day := range map[string]string{"est-1": "2026-12-01", "est-5": "2026-12-05", "dom-6": "2026-12-06", "sem-lun-7": "2026-12-07", "sem-hoy-8": "2026-12-08", "sem-dom-13": "2026-12-13", "lun-14": "2026-12-14"} {
		addFechada(f, id, day, "computer")
	}
	return f
}

// En Espera suma las acciones de esta semana (lunes a domingo) y las estancadas hace 3 días o más (RN-38). Estancada gana; el domingo anterior, con 2 días, también entra; el lunes siguiente queda fuera del corte. Orden: vencidos primero, después por fecha.
func TestTodayWaitingWeekAndStale(t *testing.T) {
	t.Parallel()
	svc, _ := newService(scheduledFixture())
	view, err := svc.Today(context.Background(), userA)
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	var got []string
	for _, w := range view.Waiting {
		got = append(got, fmt.Sprintf("%s:%s:%s:%d:%s", w.ID, w.Kind, kanban.LocalDate(w.DateKey, ba), w.DaysPending, w.DueStatus))
		if w.ActionDate == nil || !w.ActionDate.Equal(w.DateKey) || w.DelegatedTo != nil || w.FollowUpDate != nil || w.UpdatedAt == nil {
			t.Fatalf("ítem %+v: action_date debe ser la fecha clave, updated_at tiene que venir y lo demás, vacío", w)
		}
	}
	want := "est-1:stale:2026-12-01:7:overdue,est-5:stale:2026-12-05:3:overdue,dom-6:week:2026-12-06:0:overdue,sem-lun-7:week:2026-12-07:0:overdue,sem-hoy-8:week:2026-12-08:0:none,sem-dom-13:week:2026-12-13:0:none"
	if strings.Join(got, ",") != want {
		t.Fatalf("en espera = %v, want %s", got, want)
	}
}

// Quedan fuera de las de esta semana y las estancadas: las de Algún día, las delegadas, los recordatorios, las hechas, las ajenas y las sin fecha (RN-45, RN-38).
func TestTodayWaitingScheduledExclusions(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.addContext(userA, inbox.Context{ID: "ctx-delegate", Code: inbox.DelegateContextCode, Name: "Delegar", IsSystem: true})
	addFechada(f, "algun-dia", "2026-12-01", "computer")
	addFechada(f, "algun-dia-semana", "2026-12-08", "computer")
	for i := range f.actions {
		if strings.HasPrefix(f.actions[i].na.ID, "algun-dia") {
			f.actions[i].na.Someday = true
		}
	}
	addFechada(f, "delegada", "2026-12-01", inbox.DelegateContextCode)
	f.addAction(fakeAction{na: inbox.NextAction{ID: "hecha", UserID: userA, ContextID: "ctx-compu", ActionDate: datePtr("2026-12-01")}, done: true, code: "computer"})
	f.addAction(fakeAction{na: inbox.NextAction{ID: "ajena", UserID: userB, ContextID: "ctx-ajeno", ActionDate: datePtr("2026-12-01")}, code: "computer"})
	svc, _ := newService(f)
	view, err := svc.Today(context.Background(), userA)
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	if len(view.Waiting) != 0 {
		t.Fatalf("en espera = %+v, want vacío", view.Waiting)
	}
	if len(view.Actions) != 0 {
		t.Fatalf("acciones = %+v, want vacío (Algún día no va a Para hoy)", view.Actions)
	}
}

// sinFechaRepo suma a TodayActions una fila sin ActionDate. La base no la devuelve (filtra action_date < corte): es el caso que cubre el guard de waiting.
type sinFechaRepo struct{ *fakeRepo }

func (r sinFechaRepo) TodayActions(ctx context.Context, userID string, before time.Time) ([]kanban.TodayAction, error) {
	rows, err := r.fakeRepo.TodayActions(ctx, userID, before)
	return append([]kanban.TodayAction{{NextAction: inbox.NextAction{ID: "sin-fecha", UserID: userID, Title: "Sin fecha", ContextID: "ctx-compu"}}}, rows...), err
}

// Una acción sin ActionDate no entra a En Espera y no tumba Today: sin fecha no hay semana ni atraso que medir.
func TestTodayWaitingSkipsActionWithoutDate(t *testing.T) {
	t.Parallel()
	svc := NewService(sinFechaRepo{scheduledFixture()}, &fakeIDs{}, clock.Fake{T: now})
	view, err := svc.Today(context.Background(), userA)
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	var got []string
	for _, w := range view.Waiting {
		got = append(got, w.ID)
	}
	if want := "est-1,est-5,dom-6,sem-lun-7,sem-hoy-8,sem-dom-13"; strings.Join(got, ",") != want {
		t.Fatalf("en espera = %v, want %s", got, want)
	}
}

// Si la consulta de las acciones con fecha o el inicio de la semana siguiente fallan, Today sube el error. No va en paralelo: el seam es global.
func TestTodayWaitingScheduledErrors(t *testing.T) {
	f := fixture()
	f.fail["TodayActions#2"] = errBoom
	svc, _ := newService(f)
	if _, err := svc.Today(context.Background(), userA); !errors.Is(err, errBoom) {
		t.Fatalf("listar con fecha: err = %v, want errBoom", err)
	}
	failStartOfDay(t, "2026-12-14")
	svc, _ = newService(fixture())
	if _, err := svc.Today(context.Background(), userA); !errors.Is(err, errBoom) {
		t.Fatalf("inicio de la semana siguiente: err = %v, want errBoom", err)
	}
}

// Para hoy o para mañana pasa al repo la fecha de ese día y el plan donde entra; quitar saca la acción de los planes de esos días (issue #172). Hoy es 2026-12-08 en Buenos Aires.
func TestUpdateNextActionSetsPlanDays(t *testing.T) {
	t.Parallel()
	yes, no := true, false
	tests := []struct {
		name       string
		in         inbound.UpdateInput
		wantDate   *time.Time
		wantAdd    *string
		wantRemove []string
	}{
		{name: "para hoy entra a hoy y sale de mañana", in: inbound.UpdateInput{Today: &yes}, wantDate: datePtr("2026-12-08"), wantAdd: strPtr("2026-12-08"), wantRemove: []string{"2026-12-09"}},
		{name: "quitar de hoy saca de hoy", in: inbound.UpdateInput{Today: &no}, wantRemove: []string{"2026-12-08"}},
		{name: "para mañana entra a mañana y no toca hoy", in: inbound.UpdateInput{Tomorrow: &yes}, wantDate: datePtr("2026-12-09"), wantAdd: strPtr("2026-12-09")},
		{name: "quitar de mañana saca de hoy y de mañana", in: inbound.UpdateInput{Tomorrow: &no}, wantRemove: []string{"2026-12-08", "2026-12-09"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, _ := newService(f)
			if err := svc.UpdateNextAction(context.Background(), userA, "act-1", tt.in); err != nil {
				t.Fatalf("UpdateNextAction: %v", err)
			}
			if len(f.dateSets) != 1 {
				t.Fatalf("llamadas al repo = %d, want 1", len(f.dateSets))
			}
			got := f.dateSets[0]
			sameDate := (got.date == nil && tt.wantDate == nil) || (got.date != nil && tt.wantDate != nil && got.date.Equal(*tt.wantDate))
			sameAdd := (got.add == nil && tt.wantAdd == nil) || (got.add != nil && tt.wantAdd != nil && *got.add == *tt.wantAdd)
			if got.userID != userA || got.actionID != "act-1" || !sameDate || !sameAdd || !slices.Equal(got.remove, tt.wantRemove) || got.planID != "new-1" {
				t.Fatalf("SetActionDay = %+v, want fecha %v, agregar %v, quitar %v", got, tt.wantDate, tt.wantAdd, tt.wantRemove)
			}
		})
	}
}

// Un plan sin lugar para la acción (plan-full) sube sin escribir la fecha: el repo no guarda nada.
func TestUpdateNextActionDayPlanFull(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.fail["SetActionDay"] = dailyplan.ErrPlanFull
	svc, _ := newService(f)
	yes := true
	if err := svc.UpdateNextAction(context.Background(), userA, "act-1", inbound.UpdateInput{Today: &yes}); !errors.Is(err, dailyplan.ErrPlanFull) {
		t.Fatalf("err = %v, want ErrPlanFull", err)
	}
	if len(f.dateSets) != 0 {
		t.Fatalf("rechazado pero escribió: %+v", f.dateSets)
	}
}

// Sin id nuevo no hay llamada al repo: el plan que se crea necesita el id.
func TestUpdateNextActionDayIDError(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, ids := newService(f)
	ids.err = errBoom
	yes := true
	if err := svc.UpdateNextAction(context.Background(), userA, "act-1", inbound.UpdateInput{Today: &yes}); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
	if len(f.dateSets) != 0 {
		t.Fatalf("sin id pero escribió: %+v", f.dateSets)
	}
}

// Una delegada o una de Algún día no va a Para hoy ni a Para mañana (action-not-plannable); quitarles la fecha sí se permite.
func TestUpdateNextActionDayRejectsSomedayAndDelegated(t *testing.T) {
	t.Parallel()
	yes, no := true, false
	tests := []struct {
		name     string
		actionID string
		in       inbound.UpdateInput
		wantErr  error
	}{
		{name: "algún día para hoy", actionID: "act-algun-dia", in: inbound.UpdateInput{Today: &yes}, wantErr: dailyplan.ErrActionNotPlannable},
		{name: "algún día para mañana", actionID: "act-algun-dia", in: inbound.UpdateInput{Tomorrow: &yes}, wantErr: dailyplan.ErrActionNotPlannable},
		{name: "delegada para hoy", actionID: "act-delegada", in: inbound.UpdateInput{Today: &yes}, wantErr: dailyplan.ErrActionNotPlannable},
		{name: "delegada para mañana", actionID: "act-delegada", in: inbound.UpdateInput{Tomorrow: &yes}, wantErr: dailyplan.ErrActionNotPlannable},
		{name: "quitar de hoy a una de algún día", actionID: "act-algun-dia", in: inbound.UpdateInput{Today: &no}},
		{name: "quitar de mañana a una delegada", actionID: "act-delegada", in: inbound.UpdateInput{Tomorrow: &no}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := dueFixture()
			f.addAction(fakeAction{na: inbox.NextAction{ID: "act-algun-dia", UserID: userA, Title: "Algún día", ContextID: "ctx-compu", Someday: true}, code: "computer"})
			f.addAction(fakeAction{na: inbox.NextAction{ID: "act-delegada", UserID: userA, Title: "Delegada", ContextID: "ctx-delegar", Delegation: &inbox.Delegation{To: "Ana", FollowUp: now}}, code: inbox.DelegateContextCode})
			svc, _ := newService(f)
			err := svc.UpdateNextAction(context.Background(), userA, tt.actionID, tt.in)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil && len(f.dateSets) != 0 {
				t.Fatalf("rechazado pero escribió: %+v", f.dateSets)
			}
			if tt.wantErr == nil && len(f.dateSets) != 1 {
				t.Fatalf("quitar la fecha no escribió: %+v", f.dateSets)
			}
		})
	}
}

// editFixture suma a la de Delegar una acción con fecha, una vencida y un recordatorio: lo que usan los tests de EditNextAction (RN-60).
func editFixture() *fakeRepo {
	f := delegarFixture()
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-hoy", UserID: userA, Title: "De hoy", ContextID: "ctx-compu", ActionDate: datePtr("2026-12-08")}, code: "computer"})
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-vencida", UserID: userA, Title: "Vencida", ContextID: "ctx-compu", ActionDate: datePtr("2026-12-05")}, code: "computer"})
	f.addAction(fakeAction{na: inbox.NextAction{ID: "rec-proximo", UserID: userA, Title: "Recordatorio", ContextID: "ctx-compu", IsReminder: true, ReminderAt: &now, WarnBeforeHours: 24}, code: "computer"})
	return f
}

// sameDayChange compara dos cambios de planes; la fecha se compara por instante, no por zona.
func sameDayChange(a, b *outbound.DayChange) bool {
	if a == nil || b == nil {
		return a == b
	}
	sameDate := (a.Date == nil && b.Date == nil) || (a.Date != nil && b.Date != nil && a.Date.Equal(*b.Date))
	return sameDate && reflect.DeepEqual(a.Add, b.Add) && slices.Equal(a.Remove, b.Remove) && a.NewPlanID == b.NewPlanID
}

// La fecha nueva arma el cambio de planes según la tabla de RN-60: hoy entra al de hoy y sale del de mañana; mañana entra al de mañana; otra fecha o ninguna salen de los dos.
func TestEditNextActionSetsDayPlans(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		actionID string
		day      *string
		want     *outbound.DayChange
	}{
		{name: "sin fecha a hoy: entra al plan de hoy y sale del de mañana", actionID: "act-1", day: strPtr("2026-12-08"), want: &outbound.DayChange{Date: datePtr("2026-12-08"), Add: strPtr("2026-12-08"), Remove: []string{"2026-12-09"}, NewPlanID: "new-1"}},
		{name: "sin fecha a mañana: entra al plan de mañana", actionID: "act-1", day: strPtr("2026-12-09"), want: &outbound.DayChange{Date: datePtr("2026-12-09"), Add: strPtr("2026-12-09"), NewPlanID: "new-1"}},
		{name: "de hoy a otro día: sale de los dos planes", actionID: "act-hoy", day: strPtr("2026-12-20"), want: &outbound.DayChange{Date: datePtr("2026-12-20"), Remove: []string{"2026-12-08", "2026-12-09"}, NewPlanID: "new-1"}},
		{name: "de hoy a sin fecha: sale de los dos planes y no lleva fecha", actionID: "act-hoy", want: &outbound.DayChange{Remove: []string{"2026-12-08", "2026-12-09"}, NewPlanID: "new-1"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := editFixture()
			svc, _ := newService(f)
			in := inbound.EditInput{Title: "Revisar contrato", ActionDate: tt.day}
			if err := svc.EditNextAction(context.Background(), userA, tt.actionID, in); err != nil {
				t.Fatalf("EditNextAction: %v", err)
			}
			if len(f.edits) != 1 || !sameDayChange(f.edits[0].edit.Day, tt.want) {
				t.Fatalf("edits = %+v, want Day %+v", f.edits, tt.want)
			}
		})
	}
}

// Si la fecha pedida es la guardada, no hay cambio de planes. Una vencida con su mismo día cambia solo el título y no toca el plan (Review Focus 2).
func TestEditNextActionKeepsPlansWhenDayUnchanged(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		actionID string
		day      *string
	}{
		{name: "con la fecha de hoy guardada", actionID: "act-hoy", day: strPtr("2026-12-08")},
		{name: "vencida con su misma fecha", actionID: "act-vencida", day: strPtr("2026-12-05")},
		{name: "sin fecha guardada ni pedida", actionID: "act-1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := editFixture()
			svc, _ := newService(f)
			in := inbound.EditInput{Title: "Título nuevo", ActionDate: tt.day}
			if err := svc.EditNextAction(context.Background(), userA, tt.actionID, in); err != nil {
				t.Fatalf("EditNextAction: %v", err)
			}
			if len(f.edits) != 1 || f.edits[0].edit.Day != nil || f.edits[0].edit.Title != "Título nuevo" {
				t.Fatalf("edits = %+v, want solo el título y Day nil", f.edits)
			}
		})
	}
}

// Una delegada guarda persona y seguimiento, sin planes ni recordatorio. El seguimiento sube al inicio de ese día en la zona del usuario (ADR-0014).
func TestEditNextActionSavesDelegation(t *testing.T) {
	t.Parallel()
	f := editFixture()
	svc, _ := newService(f)
	in := inbound.EditInput{Title: "Pedir el informe", Description: "  Con plazo  ", DelegatedTo: strPtr("  Ana "), FollowUpDate: strPtr("2026-12-20")}
	if err := svc.EditNextAction(context.Background(), userA, "act-delegada", in); err != nil {
		t.Fatalf("EditNextAction: %v", err)
	}
	if len(f.edits) != 1 {
		t.Fatalf("edits = %+v, want una llamada", f.edits)
	}
	edit := f.edits[0].edit
	if d := edit.Delegation; d == nil || d.To != "Ana" || !d.FollowUp.Equal(dayStart("2026-12-20")) {
		t.Fatalf("Delegation = %+v, want Ana con seguimiento el 2026-12-20", d)
	}
	if edit.Day != nil || edit.Reminder != nil || edit.Description == nil || *edit.Description != "Con plazo" {
		t.Fatalf("edit = %+v, want Day y Reminder nil, y la descripción recortada", edit)
	}
}

// Un recordatorio guarda su hora y sus horas de aviso, sin planes ni delegación. Sin descripción, la guarda nil.
func TestEditNextActionSavesReminder(t *testing.T) {
	t.Parallel()
	f := editFixture()
	svc, _ := newService(f)
	later := now.Add(72 * time.Hour)
	in := inbound.EditInput{Title: "Llamar al banco", ReminderAt: &later, WarnBeforeHours: intPtr(6)}
	if err := svc.EditNextAction(context.Background(), userA, "rec-proximo", in); err != nil {
		t.Fatalf("EditNextAction: %v", err)
	}
	if len(f.edits) != 1 {
		t.Fatalf("edits = %+v, want una llamada", f.edits)
	}
	edit := f.edits[0].edit
	if edit.Title != "Llamar al banco" || edit.Description != nil || edit.Day != nil || edit.Delegation != nil {
		t.Fatalf("edit = %+v, want título nuevo, sin descripción, planes ni delegación", edit)
	}
	if r := edit.Reminder; r == nil || !r.At.Equal(later) || r.WarnBeforeHours != 6 {
		t.Fatalf("Reminder = %+v, want %v con 6 horas de aviso", r, later)
	}
}

// Los extremos del aviso (0 y 720 horas, RN-60) llegan al repo tal cual.
func TestEditNextActionReminderWarnBounds(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		warn int
	}{{name: "0 horas", warn: 0}, {name: "720 horas", warn: 720}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := editFixture()
			svc, _ := newService(f)
			later := now.Add(72 * time.Hour)
			in := inbound.EditInput{Title: "Llamar al banco", ReminderAt: &later, WarnBeforeHours: intPtr(tt.warn)}
			if err := svc.EditNextAction(context.Background(), userA, "rec-proximo", in); err != nil {
				t.Fatalf("EditNextAction: %v", err)
			}
			if len(f.edits) != 1 {
				t.Fatalf("edits = %+v, want una llamada", f.edits)
			}
			if r := f.edits[0].edit.Reminder; r == nil || r.WarnBeforeHours != tt.warn {
				t.Fatalf("Reminder = %+v, want %d horas de aviso", r, tt.warn)
			}
		})
	}
}

// Lo que no cumple RN-60 responde su error y no llega al repo: título, descripción, fecha, aviso, hecha, ajena y los campos de otro tipo.
func TestEditNextActionRejectsWithoutWriting(t *testing.T) {
	t.Parallel()
	later := now.Add(72 * time.Hour)
	tests := []struct {
		name     string
		actionID string
		in       inbound.EditInput
		wantErr  error
	}{
		{name: "título vacío", actionID: "act-1", in: inbound.EditInput{Title: "  "}, wantErr: inbox.ErrInvalidTitle},
		{name: "descripción de 5001 puntos de código", actionID: "act-1", in: inbound.EditInput{Title: "Revisar", Description: strings.Repeat("ñ", 5001)}, wantErr: kanban.ErrInvalidActionDescription},
		{name: "fecha que no existe", actionID: "act-1", in: inbound.EditInput{Title: "Revisar", ActionDate: strPtr("2026-02-30")}, wantErr: kanban.ErrInvalidActionDate},
		{name: "acción hecha (409)", actionID: "act-2", in: inbound.EditInput{Title: "Revisar"}, wantErr: kanban.ErrAlreadyDone},
		{name: "versión desactualizada (409)", actionID: "act-1", in: inbound.EditInput{Title: "Revisar", UpdatedAt: now}, wantErr: kanban.ErrActionChanged},
		{name: "acción ajena responde no encontrado (RN-19)", actionID: "act-ajena", in: inbound.EditInput{Title: "Revisar"}, wantErr: kanban.ErrNotFound},
		{name: "acción inexistente", actionID: "nope", in: inbound.EditInput{Title: "Revisar"}, wantErr: kanban.ErrNotFound},
		{name: "aviso de 721 horas", actionID: "rec-proximo", in: inbound.EditInput{Title: "Revisar", ReminderAt: &later, WarnBeforeHours: intPtr(721)}, wantErr: kanban.ErrInvalidWarnBeforeHours},
		{name: "recordatorio sin reminder_at", actionID: "rec-proximo", in: inbound.EditInput{Title: "Revisar", WarnBeforeHours: intPtr(6)}, wantErr: inbox.ErrInvalidReminder},
		{name: "recordatorio sin aviso", actionID: "rec-proximo", in: inbound.EditInput{Title: "Revisar", ReminderAt: &later}, wantErr: kanban.ErrInvalidWarnBeforeHours},
		{name: "recordatorio sin hora ni aviso", actionID: "rec-proximo", in: inbound.EditInput{Title: "Revisar"}, wantErr: inbox.ErrInvalidReminder},
		{name: "recordatorio con fecha", actionID: "rec-proximo", in: inbound.EditInput{Title: "Revisar", ActionDate: strPtr("2026-12-08"), ReminderAt: &later, WarnBeforeHours: intPtr(6)}, wantErr: kanban.ErrActionDateNotAllowed},
		{name: "recordatorio con persona", actionID: "rec-proximo", in: inbound.EditInput{Title: "Revisar", DelegatedTo: strPtr("Ana"), ReminderAt: &later, WarnBeforeHours: intPtr(6)}, wantErr: inbox.ErrReminderNotDelegable},
		{name: "recordatorio con seguimiento", actionID: "rec-proximo", in: inbound.EditInput{Title: "Revisar", FollowUpDate: strPtr("2026-12-20"), ReminderAt: &later, WarnBeforeHours: intPtr(6)}, wantErr: inbox.ErrReminderNotDelegable},
		{name: "acción común con reminder (422)", actionID: "act-1", in: inbound.EditInput{Title: "Revisar", ReminderAt: &later, WarnBeforeHours: intPtr(6)}, wantErr: kanban.ErrNotAReminder},
		{name: "acción común solo con aviso (422)", actionID: "act-1", in: inbound.EditInput{Title: "Revisar", WarnBeforeHours: intPtr(6)}, wantErr: kanban.ErrNotAReminder},
		{name: "acción común solo con reminder_at (422)", actionID: "act-1", in: inbound.EditInput{Title: "Revisar", ReminderAt: &later}, wantErr: kanban.ErrNotAReminder},
		{name: "delegada con fecha", actionID: "act-delegada", in: inbound.EditInput{Title: "Pedir", ActionDate: strPtr("2026-12-08"), DelegatedTo: strPtr("Ana"), FollowUpDate: strPtr("2026-12-20")}, wantErr: kanban.ErrActionDateNotAllowed},
		{name: "delegada sin persona", actionID: "act-delegada", in: inbound.EditInput{Title: "Pedir", FollowUpDate: strPtr("2026-12-20")}, wantErr: inbox.ErrDelegatedToRequired},
		{name: "fuera de Delegar con persona", actionID: "act-1", in: inbound.EditInput{Title: "Revisar", DelegatedTo: strPtr("Ana"), FollowUpDate: strPtr("2026-12-20")}, wantErr: inbox.ErrDelegationNotAllowed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := editFixture()
			svc, _ := newService(f)
			if err := svc.EditNextAction(context.Background(), userA, tt.actionID, tt.in); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(f.edits) != 0 {
				t.Fatalf("rechazado pero escribió: %+v", f.edits)
			}
		})
	}
}

// Los fallos de la base, de la zona horaria y del id del plan salen sin escribir.
func TestEditNextActionErrors(t *testing.T) {
	t.Parallel()
	revisar := inbound.EditInput{Title: "Revisar"}
	conFecha := inbound.EditInput{Title: "Revisar", ActionDate: strPtr("2026-12-08")}
	delegada := inbound.EditInput{Title: "Pedir", DelegatedTo: strPtr("Ana"), FollowUpDate: strPtr("2026-12-20")}
	tests := []struct {
		name     string
		fail     string // operación del repo que falla con errBoom
		idsErr   bool   // el id del plan nuevo falla
		actionID string
		in       inbound.EditInput
	}{
		{name: "buscar la acción", fail: "FindAction", actionID: "act-1", in: revisar},
		{name: "zona horaria de la fecha", fail: "UserTimezone", actionID: "act-1", in: conFecha},
		{name: "zona horaria del seguimiento de Delegar", fail: "UserTimezone", actionID: "act-delegada", in: delegada},
		{name: "guardar la edición", fail: "EditAction", actionID: "act-1", in: revisar},
		{name: "id del plan nuevo", idsErr: true, actionID: "act-1", in: conFecha},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := editFixture()
			if tt.fail != "" {
				f.fail[tt.fail] = errBoom
			}
			svc, _ := newService(f)
			if tt.idsErr {
				svc = NewService(f, &fakeIDs{err: errBoom}, clock.Fake{T: now})
			}
			if err := svc.EditNextAction(context.Background(), userA, tt.actionID, tt.in); !errors.Is(err, errBoom) {
				t.Fatalf("err = %v, want errBoom", err)
			}
			if len(f.edits) != 0 {
				t.Fatalf("falló pero escribió: %+v", f.edits)
			}
		})
	}
}

// Un día que la zona del usuario no tiene responde el error del inicio del día, sin escribir. No va en paralelo: el seam es global.
func TestEditNextActionStartOfDayError(t *testing.T) {
	failStartOfDay(t, "2026-12-08")
	f := editFixture()
	svc, _ := newService(f)
	in := inbound.EditInput{Title: "Revisar", ActionDate: strPtr("2026-12-08")}
	if err := svc.EditNextAction(context.Background(), userA, "act-1", in); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
	if len(f.edits) != 0 {
		t.Fatalf("falló pero escribió: %+v", f.edits)
	}
}

// recordatorioAt es la hora del recordatorio de editFixture guardado (RN-60).
var recordatorioAt = now.Add(72 * time.Hour)

func timePtr(t time.Time) *time.Time { return &t }

// saveAs deja la acción como la dejó un guardado: su contenido (fn) y su versión (at).
func saveAs(t *testing.T, f *fakeRepo, id string, at time.Time, fn func(a *fakeAction)) {
	t.Helper()
	for i := range f.actions {
		if f.actions[i].na.ID == id {
			fn(&f.actions[i])
			f.actions[i].na.UpdatedAt = at
			return
		}
	}
	t.Fatalf("no hay acción %s", id)
}

// guardado deja las acciones de editFixture como las dejó el guardado original (RN-60): su contenido y la versión now. Los tests de reintento reenvían pedidos con la versión vieja.
func guardado(t *testing.T, f *fakeRepo) {
	t.Helper()
	saveAs(t, f, "act-1", now, func(*fakeAction) {})
	saveAs(t, f, "act-hoy", now, func(a *fakeAction) {
		a.na.Title, a.na.Description, a.na.ActionDate = "De hoy", strPtr("Nota"), datePtr("2026-12-09")
	})
	saveAs(t, f, "act-delegada", now, func(a *fakeAction) {
		a.na.Title, a.na.Description = "Pedir el informe", strPtr("Con plazo")
		a.na.Delegation = &inbox.Delegation{To: "Ana", FollowUp: dayStart("2026-12-20")}
	})
	saveAs(t, f, "rec-proximo", now, func(a *fakeAction) {
		a.na.Title, a.na.ReminderAt, a.na.WarnBeforeHours = "Llamar al banco", timePtr(recordatorioAt), 6
	})
}

// Un reintento: el guardado original llegó a la base, pero la respuesta se perdió y el cliente reenvía el mismo pedido con la versión vieja. Lo guardado ya es lo pedido: responde nil y no escribe (RN-60). El recordatorio con nanosegundos sigue siendo el mismo instante: la base guarda microsegundos.
func TestEditNextActionRetryAfterSave(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		actionID string
		in       inbound.EditInput
	}{
		{name: "acción sin fecha", actionID: "act-1", in: inbound.EditInput{Title: "Revisar contrato", Description: ""}},
		{name: "acción con fecha y descripción", actionID: "act-hoy", in: inbound.EditInput{Title: "De hoy", Description: "Nota", ActionDate: strPtr("2026-12-09")}},
		{name: "delegada", actionID: "act-delegada", in: inbound.EditInput{Title: "Pedir el informe", Description: "Con plazo", DelegatedTo: strPtr("Ana"), FollowUpDate: strPtr("2026-12-20")}},
		{name: "recordatorio", actionID: "rec-proximo", in: inbound.EditInput{Title: "Llamar al banco", ReminderAt: timePtr(recordatorioAt), WarnBeforeHours: intPtr(6)}},
		{name: "recordatorio con nanosegundos", actionID: "rec-proximo", in: inbound.EditInput{Title: "Llamar al banco", ReminderAt: timePtr(recordatorioAt.Add(789 * time.Nanosecond)), WarnBeforeHours: intPtr(6)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := editFixture()
			guardado(t, f)
			svc, _ := newService(f)
			in := tt.in
			in.UpdatedAt = now.Add(-time.Hour) // la versión que vio el cliente antes del guardado
			if err := svc.EditNextAction(context.Background(), userA, tt.actionID, in); err != nil {
				t.Fatalf("EditNextAction: %v, want nil: lo guardado ya es lo pedido", err)
			}
			if len(f.edits) != 0 {
				t.Fatalf("el reintento escribió: %+v", f.edits)
			}
		})
	}
}

// Si lo guardado no es lo pedido, sigue siendo un conflicto (409) y no escribe: cada campo distinto y un campo de otro tipo que lo guardado no tiene. Una fecha que no existe tampoco pasa a 422: con versión vieja, el 409 manda.
func TestEditNextActionStaleDiffersConflicts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		actionID string
		in       inbound.EditInput
	}{
		{name: "título distinto", actionID: "act-hoy", in: inbound.EditInput{Title: "Otro", Description: "Nota", ActionDate: strPtr("2026-12-09")}},
		{name: "descripción distinta", actionID: "act-hoy", in: inbound.EditInput{Title: "De hoy", Description: "Otra", ActionDate: strPtr("2026-12-09")}},
		{name: "descripción borrada", actionID: "act-hoy", in: inbound.EditInput{Title: "De hoy", ActionDate: strPtr("2026-12-09")}},
		{name: "fecha distinta", actionID: "act-hoy", in: inbound.EditInput{Title: "De hoy", Description: "Nota", ActionDate: strPtr("2026-12-10")}},
		{name: "fecha quitada", actionID: "act-hoy", in: inbound.EditInput{Title: "De hoy", Description: "Nota"}},
		{name: "fecha que no existe", actionID: "act-1", in: inbound.EditInput{Title: "Revisar contrato", ActionDate: strPtr("2026-02-30")}},
		{name: "persona de Delegar en una común", actionID: "act-hoy", in: inbound.EditInput{Title: "De hoy", Description: "Nota", DelegatedTo: strPtr("Ana"), FollowUpDate: strPtr("2026-12-20")}},
		{name: "recordatorio en una común", actionID: "act-1", in: inbound.EditInput{Title: "Revisar contrato", ReminderAt: timePtr(recordatorioAt), WarnBeforeHours: intPtr(6)}},
		{name: "persona distinta en una delegada", actionID: "act-delegada", in: inbound.EditInput{Title: "Pedir el informe", Description: "Con plazo", DelegatedTo: strPtr("Luis"), FollowUpDate: strPtr("2026-12-20")}},
		{name: "seguimiento distinto en una delegada", actionID: "act-delegada", in: inbound.EditInput{Title: "Pedir el informe", Description: "Con plazo", DelegatedTo: strPtr("Ana"), FollowUpDate: strPtr("2026-12-21")}},
		{name: "delegada sin campos de Delegar", actionID: "act-delegada", in: inbound.EditInput{Title: "Pedir el informe", Description: "Con plazo"}},
		{name: "delegada con fecha", actionID: "act-delegada", in: inbound.EditInput{Title: "Pedir el informe", Description: "Con plazo", ActionDate: strPtr("2026-12-09"), DelegatedTo: strPtr("Ana"), FollowUpDate: strPtr("2026-12-20")}},
		{name: "hora distinta en un recordatorio", actionID: "rec-proximo", in: inbound.EditInput{Title: "Llamar al banco", ReminderAt: timePtr(recordatorioAt.Add(time.Hour)), WarnBeforeHours: intPtr(6)}},
		{name: "aviso distinto en un recordatorio", actionID: "rec-proximo", in: inbound.EditInput{Title: "Llamar al banco", ReminderAt: timePtr(recordatorioAt), WarnBeforeHours: intPtr(7)}},
		{name: "recordatorio sin hora", actionID: "rec-proximo", in: inbound.EditInput{Title: "Llamar al banco", WarnBeforeHours: intPtr(6)}},
		{name: "recordatorio con fecha", actionID: "rec-proximo", in: inbound.EditInput{Title: "Llamar al banco", ActionDate: strPtr("2026-12-09"), ReminderAt: timePtr(recordatorioAt), WarnBeforeHours: intPtr(6)}},
		{name: "recordatorio con persona", actionID: "rec-proximo", in: inbound.EditInput{Title: "Llamar al banco", DelegatedTo: strPtr("Ana"), ReminderAt: timePtr(recordatorioAt), WarnBeforeHours: intPtr(6)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := editFixture()
			guardado(t, f)
			svc, _ := newService(f)
			in := tt.in
			in.UpdatedAt = now.Add(-time.Hour)
			if err := svc.EditNextAction(context.Background(), userA, tt.actionID, in); !errors.Is(err, kanban.ErrActionChanged) {
				t.Fatalf("err = %v, want ErrActionChanged", err)
			}
			if len(f.edits) != 0 {
				t.Fatalf("conflicto escribió: %+v", f.edits)
			}
		})
	}
}

// Si otro guardado gana la carrera (la lectura vio la versión vieja y el repo, al bloquear, ya no), la edición relee y aplica la misma comparación: lo que quedó igual es nil, otra cosa 409, hecha es already-done y, si la relectura falla, sube ese error. No escribe en ningún caso.
func TestEditNextActionRaceWithOriginalSave(t *testing.T) {
	t.Parallel()
	sameAsTheRetry := func(a *fakeAction) { a.na.Title, a.na.ActionDate = "Revisar contrato", datePtr("2026-12-09") }
	tests := []struct {
		name      string
		saved     func(a *fakeAction) // lo que dejó el guardado que ganó la carrera
		rereadErr bool
		wantErr   error
	}{
		{name: "quedó lo mismo: es un reintento", saved: sameAsTheRetry},
		{name: "quedó otra cosa: conflicto", saved: func(a *fakeAction) { a.na.Title, a.na.ActionDate = "Otra", datePtr("2026-12-09") }, wantErr: kanban.ErrActionChanged},
		{name: "quedó hecha: ya está hecha", saved: func(a *fakeAction) { sameAsTheRetry(a); a.done = true }, wantErr: kanban.ErrAlreadyDone},
		{name: "releer falla: sube el error", saved: sameAsTheRetry, rereadErr: true, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := editFixture()
			saveAs(t, f, "act-1", now.Add(-time.Hour), func(*fakeAction) {}) // la versión que leyó la edición
			f.fail["EditAction"] = kanban.ErrActionChanged                   // al bloquear, la base ya tiene otra versión
			f.raceSave = func() { saveAs(t, f, "act-1", now, tt.saved) }
			if tt.rereadErr {
				f.fail["FindAction#2"] = errBoom
			}
			svc, _ := newService(f)
			in := inbound.EditInput{Title: "Revisar contrato", ActionDate: strPtr("2026-12-09"), UpdatedAt: now.Add(-time.Hour)}
			if err := svc.EditNextAction(context.Background(), userA, "act-1", in); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(f.edits) != 0 {
				t.Fatalf("la carrera escribió: %+v", f.edits)
			}
		})
	}
}

// Si la zona del usuario no se lee al comparar, el error sube y no escribe: sin la zona no se sabe si lo guardado es lo pedido.
func TestEditNextActionStaleErrors(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		actionID string
		in       inbound.EditInput
	}{
		{name: "zona horaria de la fecha guardada", actionID: "act-1", in: inbound.EditInput{Title: "Revisar contrato"}},
		{name: "zona horaria del seguimiento de Delegar", actionID: "act-delegada", in: inbound.EditInput{Title: "Pedir el informe", Description: "Con plazo", DelegatedTo: strPtr("Ana"), FollowUpDate: strPtr("2026-12-20")}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := editFixture()
			guardado(t, f)
			f.fail["UserTimezone"] = errBoom
			svc, _ := newService(f)
			in := tt.in
			in.UpdatedAt = now.Add(-time.Hour)
			if err := svc.EditNextAction(context.Background(), userA, tt.actionID, in); !errors.Is(err, errBoom) {
				t.Fatalf("err = %v, want errBoom", err)
			}
			if len(f.edits) != 0 {
				t.Fatalf("falló pero escribió: %+v", f.edits)
			}
		})
	}
}

func TestLinkProject(t *testing.T) {
	t.Parallel()
	area, goal, empty := "area-1", "goal-1", ""
	t.Run("guarda el vínculo y devuelve el proyecto", func(t *testing.T) {
		t.Parallel()
		f := fixture()
		svc, _ := newService(f)
		p, err := svc.LinkProject(context.Background(), userA, "proj-1", &area, &goal)
		if err != nil || p.AreaID != &area || p.GoalID != &goal {
			t.Fatalf("proyecto = %+v, err = %v", p, err)
		}
	})
	t.Run("sin objetivo y quitar el vínculo", func(t *testing.T) {
		t.Parallel()
		svc, _ := newService(fixture())
		if p, err := svc.LinkProject(context.Background(), userA, "proj-1", &area, nil); err != nil || p.AreaID != &area || p.GoalID != nil {
			t.Fatalf("proyecto = %+v, err = %v", p, err)
		}
		if p, err := svc.LinkProject(context.Background(), userA, "proj-1", nil, nil); err != nil || p.AreaID != nil || p.GoalID != nil {
			t.Fatalf("proyecto = %+v, err = %v", p, err)
		}
	})
	t.Run("ids inválidos no llegan al repo y suben juntos", func(t *testing.T) {
		t.Parallel()
		f := fixture()
		f.fail["LinkProject"] = errBoom // si llegara al repo, el error sería este
		svc, _ := newService(f)
		_, err := svc.LinkProject(context.Background(), userA, "proj-1", &empty, &empty)
		if !errors.Is(err, kanban.ErrInvalidLinkArea) || !errors.Is(err, kanban.ErrInvalidLinkGoal) || errors.Is(err, errBoom) {
			t.Fatalf("err = %v, want area y objetivo inválidos", err)
		}
	})
	t.Run("proyecto ajeno o inexistente", func(t *testing.T) {
		t.Parallel()
		svc, _ := newService(fixture())
		if _, err := svc.LinkProject(context.Background(), userB, "proj-1", nil, nil); !errors.Is(err, inbox.ErrProjectNotFound) {
			t.Fatalf("err = %v, want ErrProjectNotFound", err)
		}
	})
	t.Run("los errores de validación del repo suben, y otro error se envuelve", func(t *testing.T) {
		t.Parallel()
		f := fixture()
		f.fail["LinkProject"] = kanban.ErrInvalidLinkGoal
		svc, _ := newService(f)
		if _, err := svc.LinkProject(context.Background(), userA, "proj-1", &area, &goal); !errors.Is(err, kanban.ErrInvalidLinkGoal) {
			t.Fatalf("err = %v, want ErrInvalidLinkGoal", err)
		}
		f.fail["LinkProject"] = errBoom
		if _, err := svc.LinkProject(context.Background(), userA, "proj-1", &area, &goal); !errors.Is(err, errBoom) {
			t.Fatalf("err = %v, want errBoom", err)
		}
	})
}

// EditProject guarda título recortado y descripción recortada; el repo recibe el mismo usuario y el id del path (RN-67).
func TestEditProjectStoresTitleAndDescription(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	p, err := svc.EditProject(context.Background(), userA, "proj-1", inbound.EditProjectCommand{Title: "  Renovar la licencia  ", Description: strPtr("  Llamar a sistemas  ")})
	if err != nil {
		t.Fatalf("EditProject: %v", err)
	}
	if p.Title != "Renovar la licencia" || p.Description == nil || *p.Description != "Llamar a sistemas" {
		t.Fatalf("proyecto = %+v, want título y descripción recortados", p)
	}
	want := projectEditCall{userID: userA, projectID: "proj-1", title: "Renovar la licencia", description: strPtr("Llamar a sistemas")}
	if len(f.projectEdits) != 1 || !reflect.DeepEqual(f.projectEdits[0], want) {
		t.Fatalf("llamadas al repo = %+v, want %+v", f.projectEdits, want)
	}
}

// Una descripción vacía o de solo espacios (lo que llega con null) la quita: el repo recibe nil (RN-67).
func TestEditProjectBlankDescriptionClears(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{"", "   "} {
		t.Run(fmt.Sprintf("%q", raw), func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, _ := newService(f)
			p, err := svc.EditProject(context.Background(), userA, "proj-1", inbound.EditProjectCommand{Title: "Proyecto", Description: strPtr(raw)})
			if err != nil || p.Description != nil {
				t.Fatalf("proyecto = %+v, err = %v; want descripción nil", p, err)
			}
			if len(f.projectEdits) != 1 || f.projectEdits[0].description != nil {
				t.Fatalf("repo recibió %+v, want descripción nil", f.projectEdits)
			}
		})
	}
}

// Un pedido inválido responde antes de tocar el repo: título fuera de 1..200, NUL, descripción de más de 5000 o con NUL, y descripción ausente.
func TestEditProjectValidatesBeforeTouchingRepo(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		cmd     inbound.EditProjectCommand
		wantErr error
	}{
		{name: "título vacío", cmd: inbound.EditProjectCommand{Title: "  ", Description: strPtr("Nota")}, wantErr: kanban.ErrInvalidProjectTitle},
		{name: "título ausente", cmd: inbound.EditProjectCommand{Description: strPtr("Nota")}, wantErr: kanban.ErrInvalidProjectTitle},
		{name: "título de 201 caracteres", cmd: inbound.EditProjectCommand{Title: strings.Repeat("a", 201), Description: strPtr("Nota")}, wantErr: kanban.ErrInvalidProjectTitle},
		{name: "título con NUL", cmd: inbound.EditProjectCommand{Title: "a\x00", Description: strPtr("Nota")}, wantErr: kanban.ErrInvalidProjectTitle},
		{name: "descripción ausente", cmd: inbound.EditProjectCommand{Title: "Proyecto"}, wantErr: kanban.ErrInvalidProjectDescription},
		{name: "descripción de 5001 caracteres", cmd: inbound.EditProjectCommand{Title: "Proyecto", Description: strPtr(strings.Repeat("a", 5001))}, wantErr: kanban.ErrInvalidProjectDescription},
		{name: "descripción con NUL", cmd: inbound.EditProjectCommand{Title: "Proyecto", Description: strPtr("a\x00")}, wantErr: kanban.ErrInvalidProjectDescription},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			f.fail["EditProject"] = errBoom // si llegara al repo, el error sería otro
			svc, _ := newService(f)
			if _, err := svc.EditProject(context.Background(), userA, "proj-1", tt.cmd); !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(f.projectEdits) != 0 {
				t.Fatalf("pedido inválido llegó al repo: %+v", f.projectEdits)
			}
		})
	}
}

// Cada campo inválido suma su error: título y descripción ausentes juntos.
func TestEditProjectAccumulatesFieldErrors(t *testing.T) {
	t.Parallel()
	svc, _ := newService(fixture())
	_, err := svc.EditProject(context.Background(), userA, "proj-1", inbound.EditProjectCommand{})
	if !errors.Is(err, kanban.ErrInvalidProjectTitle) || !errors.Is(err, kanban.ErrInvalidProjectDescription) {
		t.Fatalf("err = %v, want título y descripción inválidos juntos", err)
	}
}

// Lo ajeno y lo inexistente son inbox.ErrProjectNotFound (RN-19): no cambian nada.
func TestEditProjectNotFound(t *testing.T) {
	t.Parallel()
	cmd := inbound.EditProjectCommand{Title: "Nuevo", Description: strPtr("Nota")}
	tests := []struct{ name, userID, projectID string }{
		{name: "proyecto de otro usuario", userID: userA, projectID: "proj-ajeno"},
		{name: "proyecto de A visto por B", userID: userB, projectID: "proj-1"},
		{name: "proyecto inexistente", userID: userA, projectID: "nope"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, _ := newService(f)
			if _, err := svc.EditProject(context.Background(), tt.userID, tt.projectID, cmd); !errors.Is(err, inbox.ErrProjectNotFound) {
				t.Fatalf("err = %v, want inbox.ErrProjectNotFound", err)
			}
			if got := f.projects[0]; got.Title != "Renovar licencia" || got.Description != nil {
				t.Fatalf("proyecto de A cambió: %+v", got)
			}
		})
	}
}

// Un error del repo que no es de no encontrado sube envuelto, sin confundirse con ErrProjectNotFound.
func TestEditProjectRepoError(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.fail["EditProject"] = errBoom
	svc, _ := newService(f)
	_, err := svc.EditProject(context.Background(), userA, "proj-1", inbound.EditProjectCommand{Title: "Nuevo", Description: strPtr("Nota")})
	if !errors.Is(err, errBoom) || errors.Is(err, inbox.ErrProjectNotFound) {
		t.Fatalf("err = %v, want errBoom y no ErrProjectNotFound", err)
	}
}

// DeleteProject borra el proyecto del usuario, en cualquier estado, y pasa el id al repo (RN-67).
func TestDeleteProjectRemovesOwnProject(t *testing.T) {
	t.Parallel()
	f := fixture()
	svc, _ := newService(f)
	if err := svc.DeleteProject(context.Background(), userA, "proj-futuro"); err != nil {
		t.Fatalf("DeleteProject: %v", err)
	}
	want := projectDeleteCall{userID: userA, projectID: "proj-futuro"}
	if len(f.projectDeletes) != 1 || f.projectDeletes[0] != want {
		t.Fatalf("llamadas al repo = %+v, want %+v", f.projectDeletes, want)
	}
	for _, p := range f.projects {
		if p.ID == "proj-futuro" {
			t.Fatalf("el proyecto sigue en el repo: %+v", p)
		}
	}
	if len(f.projects) != 2 {
		t.Fatalf("proyectos = %+v, want solo los otros dos", f.projects)
	}
}

// Lo ajeno o inexistente es inbox.ErrProjectNotFound (RN-19) y no borra nada.
func TestDeleteProjectNotFound(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, userID, projectID string }{
		{name: "proyecto de otro usuario", userID: userA, projectID: "proj-ajeno"},
		{name: "proyecto de A visto por B", userID: userB, projectID: "proj-1"},
		{name: "proyecto inexistente", userID: userA, projectID: "nope"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := fixture()
			svc, _ := newService(f)
			if err := svc.DeleteProject(context.Background(), tt.userID, tt.projectID); !errors.Is(err, inbox.ErrProjectNotFound) {
				t.Fatalf("err = %v, want inbox.ErrProjectNotFound", err)
			}
			if len(f.projects) != 3 {
				t.Fatalf("un pedido ajeno o inexistente borró proyectos: %+v", f.projects)
			}
		})
	}
}

// Un error del repo que no es de no encontrado sube envuelto, sin confundirse con ErrProjectNotFound.
func TestDeleteProjectRepoError(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.fail["DeleteProject"] = errBoom
	svc, _ := newService(f)
	err := svc.DeleteProject(context.Background(), userA, "proj-1")
	if !errors.Is(err, errBoom) || errors.Is(err, inbox.ErrProjectNotFound) {
		t.Fatalf("err = %v, want errBoom y no ErrProjectNotFound", err)
	}
}

// Las notas llegan al repo solo al cerrar y con lugares admitidos (RN-72).
func TestUpdateProjectStatusNoteMoves(t *testing.T) {
	t.Parallel()
	archive := []reading.NoteMove{{ID: "note-1", Place: reading.Place{Type: reading.PlaceArchive}}}
	f := fixture()
	svc, _ := newService(f)
	if _, err := svc.UpdateProjectStatus(context.Background(), userA, "proj-1", inbox.ProjectCompleted, true, archive); err != nil {
		t.Fatalf("UpdateProjectStatus: %v", err)
	}
	if len(f.statusSets) != 1 || !reflect.DeepEqual(f.statusSets[0].moves, archive) {
		t.Fatalf("llamadas al repo = %+v, want una con las notas", f.statusSets)
	}
	for _, tt := range []struct {
		status inbox.ProjectStatus
		moves  []reading.NoteMove
	}{
		{inbox.ProjectPaused, archive},
		{inbox.ProjectCompleted, []reading.NoteMove{{ID: "note-1", Place: reading.Place{Type: reading.PlaceUnfiled}}}},
	} {
		if _, err := svc.UpdateProjectStatus(context.Background(), userA, "proj-1", tt.status, false, tt.moves); !errors.Is(err, reading.ErrNoteMoves) {
			t.Fatalf("%s %+v: err = %v, want reading.ErrNoteMoves", tt.status, tt.moves, err)
		}
	}
	if len(f.statusSets) != 1 {
		t.Fatalf("llamadas al repo = %+v, want ninguna nueva", f.statusSets)
	}
}

// waitingIDs resume un bloque de Recordatorios / En Espera: id y vencimiento, en orden.
func waitingIDs(ws []kanban.WaitingItem) string {
	var out []string
	for _, w := range ws {
		out = append(out, w.ID+":"+w.DueStatus)
	}
	return strings.Join(out, ",")
}

// Hoy y Mañana se separan por fecha local, no por la ventana de aviso ni por UTC (RN-38). Santiago salta de 00:00 a 01:00 el 6/9/2026: el corte de pasado mañana y la fecha de cada recordatorio tienen que respetar la zona.
func TestTodayWaitingSplitsTodayAndTomorrow(t *testing.T) {
	t.Parallel()
	for _, zone := range []struct{ name, today, tomorrow, after string }{
		{name: "America/Argentina/Buenos_Aires", today: "2026-12-08", tomorrow: "2026-12-09", after: "2026-12-10"},
		{name: "America/Santiago", today: "2026-09-04", tomorrow: "2026-09-05", after: "2026-09-06"},
		{name: "America/Santiago", today: "2026-09-05", tomorrow: "2026-09-06", after: "2026-09-07"},
		{name: "Pacific/Kiritimati", today: "2026-12-08", tomorrow: "2026-12-09", after: "2026-12-10"},
	} {
		t.Run(zone.name+" "+zone.today, func(t *testing.T) {
			t.Parallel()
			loc, err := time.LoadLocation(zone.name)
			if err != nil {
				t.Fatal(err)
			}
			at := func(day string, hour int) time.Time {
				d, err := time.Parse(time.DateOnly, day) // en UTC: la medianoche de Santiago puede no existir
				if err != nil {
					t.Fatal(err)
				}
				return time.Date(d.Year(), d.Month(), d.Day(), hour, 30, 0, 0, loc)
			}
			startOf := func(day string) time.Time {
				s, err := kanban.StartOfDay(day, loc)
				if err != nil {
					t.Fatal(err)
				}
				return s
			}
			f := fixture()
			f.timezones[userA] = zone.name
			f.addContext(userA, inbox.Context{ID: "ctx-delegar", Code: inbox.DelegateContextCode, Name: "Delegar", IsSystem: true})
			rem := func(id string, when time.Time, warn int) {
				f.addAction(fakeAction{na: inbox.NextAction{ID: id, UserID: userA, Title: id, ContextID: "ctx-compu", IsReminder: true, ReminderAt: &when, WarnBeforeHours: warn}, code: "computer"})
			}
			rem("rec-vencido", at(zone.today, 8), 0)
			rem("rec-hoy-fuera-de-ventana", at(zone.today, 23), 0)
			rem("rec-manana-fuera-de-ventana", at(zone.tomorrow, 23), 0)
			rem("rec-manana-con-aviso", at(zone.tomorrow, 1), 72)
			rem("rec-pasado-con-aviso", at(zone.after, 1), 72)
			addDelegada(f, "del-hoy", startOf(zone.today))
			addDelegada(f, "del-manana", startOf(zone.tomorrow))
			addDelegada(f, "del-pasado", startOf(zone.after))
			svc := NewService(f, &fakeIDs{}, clock.Fake{T: at(zone.today, 12)})

			view, err := svc.Today(context.Background(), userA)
			if err != nil {
				t.Fatalf("Today: %v", err)
			}
			if got, want := waitingIDs(view.Waiting), "rec-vencido:overdue,del-hoy:none,rec-hoy-fuera-de-ventana:none"; got != want {
				t.Fatalf("hoy = %s, want %s", got, want)
			}
			if got, want := waitingIDs(view.WaitingTomorrow), "del-manana:none,rec-manana-con-aviso:upcoming,rec-manana-fuera-de-ventana:none"; got != want {
				t.Fatalf("mañana = %s, want %s", got, want)
			}
		})
	}
}

// Las acciones de la semana y las estancadas no pasan a Mañana (RN-38).
func TestTodayWaitingTomorrowHasNoScheduled(t *testing.T) {
	t.Parallel()
	f := fixture()
	f.addAction(fakeAction{na: inbox.NextAction{ID: "act-manana", UserID: userA, Title: "De mañana", ContextID: "ctx-compu", ActionDate: datePtr("2026-12-09")}, code: "computer"})
	svc, _ := newService(f)
	view, err := svc.Today(context.Background(), userA)
	if err != nil || len(view.WaitingTomorrow) != 0 {
		t.Fatalf("Today = %+v, %v; want Mañana vacío", view.WaitingTomorrow, err)
	}
}

// El corte de pasado mañana que no se calcula sube como error. No va en paralelo: el seam es global.
func TestTodayWaitingStartOfDayAfterTomorrowError(t *testing.T) {
	failStartOfDay(t, "2026-12-10")
	svc, _ := newService(fixture())
	if _, err := svc.Today(context.Background(), userA); !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
}
