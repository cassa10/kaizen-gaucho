//go:build integration

package postgres

import (
	"context"
	"sync"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/inbox"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/ids"
)

func TestCreateOnce(t *testing.T) {
	e := newTestEnv(t)
	ctx := t.Context()
	store := Creations{Pool: e.pool}
	user := e.newUser(identidad.RoleMember).ID
	other := e.newUser(identidad.RoleMember).ID
	key := e.newID()
	fingerprint := []byte("pedido")
	repo := NewInboxRepository(e.pool, ids.Generator{})
	// Incluso si el INSERT terminó, un error posterior debe deshacerlo junto con la reserva.
	_, _, err := store.CreateOnce(ctx, user, key, []byte("fallido"), func(ctx context.Context) []byte {
		if err := repo.InsertItem(ctx, inbox.Item{ID: e.newID(), UserID: user, Title: "Fallido", Status: inbox.StatusPending, CreatedAt: testAt}); err != nil {
			t.Fatal(err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		id := e.newID()
		wg.Go(func() {
			got, conflict, err := store.CreateOnce(ctx, user, key, fingerprint, func(ctx context.Context) []byte {
				if err := repo.InsertItem(ctx, inbox.Item{ID: id, UserID: user, Title: "Una vez", Status: inbox.StatusPending, CreatedAt: testAt}); err != nil {
					t.Error(err)
					return nil
				}
				return []byte(id)
			})
			if err != nil || conflict || len(got) == 0 {
				t.Errorf("alta: %s %v %v", got, conflict, err)
				return
			}
			items, err := repo.ListPending(ctx, user)
			if err != nil || len(items) != 1 || items[0].ID != string(got) {
				t.Errorf("respuesta %s, ítems %v, err %v", got, items, err)
			}
		})
	}
	wg.Wait()
	create := func(context.Context) []byte { return []byte("otra") }
	if got, conflict, err := store.CreateOnce(ctx, user, key, []byte("distinto"), create); err != nil || !conflict || got != nil {
		t.Fatalf("conflicto: %s %v %v", got, conflict, err)
	}
	if got, _, err := store.CreateOnce(ctx, other, key, fingerprint, create); err != nil || string(got) != "otra" {
		t.Fatalf("otro usuario: %s %v", got, err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE creation_keys SET expires_at=now()-interval '1 minute' WHERE user_id=$1 AND request_key=$2`, user, key); err != nil {
		t.Fatal(err)
	}
	if got, _, err := store.CreateOnce(ctx, user, key, fingerprint, create); err != nil || string(got) != "otra" {
		t.Fatalf("vencida: %s %v", got, err)
	}
}
