//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
)

// Delegar (RN-37): delegated_to y follow_up_date van de a par. La base solo garantiza eso (migración 00009); el contexto Delegar lo chequea el dominio.
func TestDelegationPairConstraint(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)
	repo, segs := seededKanban(t, e, u.ID)
	computer := e.contextID(t, repo, u.ID, "computer")
	followUpDate := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)

	// insert arma una acción abierta con los campos de Delegar, directo en SQL. nil es NULL.
	insert := func(delegatedTo, followUp any) error {
		_, err := e.pool.Exec(ctx,
			`INSERT INTO next_actions (id, user_id, title, context_id, segment_id, delegated_to, follow_up_date) VALUES ($1, $2, 'delegada', $3, $4, $5, $6)`,
			e.newID(), u.ID, computer, segs[0].ID, delegatedTo, followUp)
		return err
	}

	t.Run("delegated_to sin follow_up_date se rechaza", func(t *testing.T) {
		requireSQLState(t, insert("Ana", nil), "23514")
	})
	t.Run("follow_up_date sin delegated_to se rechaza", func(t *testing.T) {
		requireSQLState(t, insert(nil, followUpDate), "23514")
	})
	t.Run("con los dos campos se acepta", func(t *testing.T) {
		if err := insert("Ana", followUpDate); err != nil {
			t.Fatalf("insertar con los dos campos: %v", err)
		}
	})
	t.Run("sin ninguno se acepta (filas anteriores a la regla)", func(t *testing.T) {
		if err := insert(nil, nil); err != nil {
			t.Fatalf("insertar sin ningún campo: %v", err)
		}
	})
}
