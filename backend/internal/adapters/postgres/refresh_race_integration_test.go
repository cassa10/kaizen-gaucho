//go:build integration

package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type gateKey struct{}

// gate frena una llamada antes de la primera sentencia que empieza con sql, hasta que se cierra resume.
type gate struct {
	sql             string
	pid             int32
	reached, resume chan struct{}
	done            chan error
}

type gateTracer struct{}

func (gateTracer) TraceQueryStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if g, ok := ctx.Value(gateKey{}).(*gate); ok && strings.HasPrefix(data.SQL, g.sql) {
		g.pid = int32(conn.PgConn().PID())
		close(g.reached)
		<-g.resume
	}
	return ctx
}

func (gateTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// Logout simultáneo con dos rotaciones: la primera confirma mientras RevokeFamily espera y la segunda corre entre su bloqueo y su UPDATE. No puede quedar ningún token vivo (ADR-0026).
func TestRevokeFamilyRacingRotationsLeavesNoLiveToken(t *testing.T) {
	e := newTestEnv(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	config := e.pool.Config()
	config.ConnConfig.Tracer = gateTracer{}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("abrir pool: %v", err)
	}
	t.Cleanup(pool.Close)
	tokens := NewRefreshTokenRepository(pool)

	u := e.newUser(identidad.RoleMember)
	family := e.newID()
	login := e.newToken(u.ID, family, "hash-logout-login")
	t0 := e.newToken(u.ID, family, "hash-logout-0")
	n1 := e.newToken(u.ID, family, "hash-logout-1")
	n2 := e.newToken(u.ID, family, "hash-logout-2")
	// t0 no puede ser la primera fila: RevokeFamily la retiene por haberla esperado y la carrera quedaría tapada.
	if err := e.tokens.Insert(ctx, login); err != nil {
		t.Fatalf("Insert: %v", err)
	}
	if err := e.tokens.Rotate(ctx, u.ID, login.ID, t0); err != nil {
		t.Fatalf("Rotate inicial: %v", err)
	}

	start := func(sql string, call func(context.Context) error) *gate {
		g := &gate{sql: sql, reached: make(chan struct{}), resume: make(chan struct{}), done: make(chan error, 1)}
		go func() { g.done <- call(context.WithValue(ctx, gateKey{}, g)) }()
		return g
	}
	await := func(c <-chan struct{}) {
		t.Helper()
		select {
		case <-c:
		case <-ctx.Done():
			t.Fatal("la llamada no llegó a la sentencia esperada")
		}
	}

	first := start("commit", func(c context.Context) error { return tokens.Rotate(c, u.ID, t0.ID, n1) })
	await(first.reached)
	logout := start("UPDATE refresh_tokens", func(c context.Context) error { return tokens.RevokeFamily(c, u.ID, family) })
	waitBlockedBy(t, e, first.pid, 1)
	close(first.resume)
	if err := <-first.done; err != nil {
		t.Fatalf("primera rotación: %v", err)
	}
	await(logout.reached)

	second := start("commit", func(c context.Context) error { return tokens.Rotate(c, u.ID, n1.ID, n2) })
	// Con la familia serializada la segunda rotación queda en la cola del logout; sin eso llega a su commit.
	uncommitted := false
	for !uncommitted && queuedBehind(ctx, t, e, logout.pid) == 0 {
		select {
		case <-second.reached:
			uncommitted = true
		case <-ctx.Done():
			t.Fatal("la segunda rotación ni se encoló ni llegó al commit")
		case <-time.After(10 * time.Millisecond):
		}
	}
	close(logout.resume)
	if uncommitted {
		waitBlockedBy(t, e, second.pid, 1)
	}
	close(second.resume)
	if err := <-logout.done; err != nil {
		t.Fatalf("RevokeFamily: %v", err)
	}
	if err := <-second.done; err != nil && !errors.Is(err, identidad.ErrAlreadyRotated) {
		t.Fatalf("segunda rotación: %v", err)
	}
	if live, err := e.tokens.FindActive(ctx, u.ID, family); !errors.Is(err, identidad.ErrNotFound) {
		t.Fatalf("quedó vivo %q tras el logout (err %v)", live.TokenHash, err)
	}
}
