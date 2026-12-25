//go:build integration

package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/ids"
	"github.com/jackc/pgx/v5/pgxpool"
)

var testAt = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

// testEnv devuelve repos sobre el pool del paquete (kaizen_app, abierto en TestMain). Aislamiento: cada test crea sus cuentas con id y email únicos y las borra por cascada al terminar.
type testEnv struct {
	t      *testing.T
	pool   *pgxpool.Pool
	users  UserRepository
	tokens RefreshTokenRepository
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	if testPool == nil {
		t.Skip("KAIZEN_TEST_MIGRATE_DATABASE_URL o KAIZEN_TEST_DATABASE_URL no definidas")
	}
	return &testEnv{t: t, pool: testPool, users: NewUserRepository(testPool), tokens: NewRefreshTokenRepository(testPool)}
}

func (e *testEnv) newID() string {
	e.t.Helper()
	id, err := ids.New()
	if err != nil {
		e.t.Fatalf("ids.New: %v", err)
	}
	return id.String()
}

// newUser crea una cuenta con email único y la borra al terminar el test (DELETE con cascada: el rol app no tiene TRUNCATE).
func (e *testEnv) newUser(role identidad.Role) identidad.User {
	e.t.Helper()
	id := e.newID()
	u := identidad.User{
		ID:           id,
		Email:        "usuario-" + id + "@kaizen.test",
		PasswordHash: "hash-de-prueba",
		DisplayName:  "Usuario de prueba",
		Role:         role,
		Status:       identidad.StatusActive,
	}
	if err := e.users.Create(context.Background(), u); err != nil {
		e.t.Fatalf("Create: %v", err)
	}
	e.t.Cleanup(func() { e.deleteUser(id) })
	return u
}

func (e *testEnv) deleteUser(id string) {
	if _, err := e.pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, id); err != nil {
		e.t.Errorf("borrar usuario de prueba: %v", err)
	}
}

func (e *testEnv) countTokens(userID string) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM refresh_tokens WHERE user_id = $1`, userID).Scan(&n); err != nil {
		e.t.Fatalf("count refresh_tokens: %v", err)
	}
	return n
}

func (e *testEnv) newToken(userID, familyID, hash string) identidad.RefreshToken {
	return identidad.RefreshToken{
		ID:        e.newID(),
		UserID:    userID,
		FamilyID:  familyID,
		TokenHash: hash,
		ExpiresAt: testAt.Add(time.Hour),
		UserAgent: "agente-de-prueba",
	}
}

func TestUserRepository(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleAdmin)

	t.Run("busca por email sin distinguir mayúsculas", func(t *testing.T) {
		got, err := e.users.FindByEmail(ctx, strings.ToUpper(u.Email))
		if err != nil {
			t.Fatalf("FindByEmail: %v", err)
		}
		if got.ID != u.ID || got.Role != identidad.RoleAdmin || got.Status != identidad.StatusActive {
			t.Fatalf("usuario = %+v", got)
		}
		if got.Timezone != "America/Argentina/Buenos_Aires" {
			t.Fatalf("timezone = %q, want default de la base", got.Timezone)
		}
	})

	t.Run("busca por id", func(t *testing.T) {
		got, err := e.users.FindByID(ctx, u.ID)
		if err != nil || got.Email != u.Email {
			t.Fatalf("FindByID = %+v, %v", got, err)
		}
	})

	t.Run("no encontrado", func(t *testing.T) {
		if _, err := e.users.FindByEmail(ctx, "nadie@kaizen.test"); !errors.Is(err, identidad.ErrNotFound) {
			t.Fatalf("FindByEmail err = %v, want ErrNotFound", err)
		}
		if _, err := e.users.FindByID(ctx, e.newID()); !errors.Is(err, identidad.ErrNotFound) {
			t.Fatalf("FindByID err = %v, want ErrNotFound", err)
		}
	})

	t.Run("email repetido en otra mayúscula da ErrEmailTaken", func(t *testing.T) {
		dup := identidad.User{
			ID: e.newID(), Email: strings.ToUpper(u.Email), PasswordHash: "x", DisplayName: "Otro",
			Role: identidad.RoleMember, Status: identidad.StatusActive,
		}
		if err := e.users.Create(ctx, dup); !errors.Is(err, identidad.ErrEmailTaken) {
			t.Fatalf("Create err = %v, want ErrEmailTaken", err)
		}
	})

	t.Run("CHECK rechaza un role fuera del enum", func(t *testing.T) {
		bad := identidad.User{
			ID: e.newID(), Email: "bad-" + e.newID() + "@kaizen.test", PasswordHash: "x", DisplayName: "x",
			Role: identidad.Role("owner"), Status: identidad.StatusActive,
		}
		if err := e.users.Create(ctx, bad); err == nil || errors.Is(err, identidad.ErrEmailTaken) {
			t.Fatalf("Create con role inválido err = %v, want error de CHECK", err)
		}
	})

	t.Run("registra último login", func(t *testing.T) {
		if err := e.users.UpdateLastLogin(ctx, u.ID); err != nil {
			t.Fatalf("UpdateLastLogin: %v", err)
		}
		got, _ := e.users.FindByID(ctx, u.ID)
		if got.LastLoginAt == nil {
			t.Fatal("last_login_at quedó vacío: UpdateLastLogin no lo guardó")
		}
	})

	t.Run("ExistsAdmin ve al admin creado", func(t *testing.T) {
		exists, err := e.users.ExistsAdmin(ctx)
		if err != nil || !exists {
			t.Fatalf("ExistsAdmin = %v, %v; want true con un admin creado", exists, err)
		}
	})

	// El índice users_single_admin lo garantiza aun con altas concurrentes (RN-20, ADR-0004 §16).
	t.Run("un segundo admin da ErrAdminExists", func(t *testing.T) {
		second := identidad.User{
			ID: e.newID(), Email: "segundo-admin-" + e.newID() + "@kaizen.test", PasswordHash: "x", DisplayName: "Otro",
			Role: identidad.RoleAdmin, Status: identidad.StatusActive,
		}
		err := e.users.Create(ctx, second)
		if err == nil {
			e.deleteUser(second.ID)
		}
		if !errors.Is(err, identidad.ErrAdminExists) {
			t.Fatalf("Create de segundo admin err = %v, want ErrAdminExists", err)
		}
	})
}

func TestRefreshTokenRepository(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	owner := e.newUser(identidad.RoleMember)
	other := e.newUser(identidad.RoleMember)
	family := e.newID()

	t.Run("insert y búsqueda por hash", func(t *testing.T) {
		tok := e.newToken(owner.ID, family, "hash-insert")
		if err := e.tokens.Insert(ctx, tok); err != nil {
			t.Fatalf("Insert: %v", err)
		}
		got, err := e.tokens.FindByHash(ctx, "hash-insert")
		if err != nil {
			t.Fatalf("FindByHash: %v", err)
		}
		if got.ID != tok.ID || got.UserID != owner.ID || got.FamilyID != family || got.UserAgent != "agente-de-prueba" || got.Revoked() || got.ReplacedByID != nil {
			t.Fatalf("fila = %+v", got)
		}
		if !got.ExpiresAt.Equal(tok.ExpiresAt) {
			t.Fatalf("expires_at = %s, want %s", got.ExpiresAt, tok.ExpiresAt)
		}
	})

	t.Run("hash desconocido", func(t *testing.T) {
		if _, err := e.tokens.FindByHash(ctx, "no-existe"); !errors.Is(err, identidad.ErrNotFound) {
			t.Fatalf("FindByHash err = %v, want ErrNotFound", err)
		}
	})

	t.Run("rotación deja la vieja revocada y la nueva en la misma familia", func(t *testing.T) {
		old := e.newToken(owner.ID, family, "hash-rot-1")
		if err := e.tokens.Insert(ctx, old); err != nil {
			t.Fatalf("Insert: %v", err)
		}
		next := e.newToken(owner.ID, family, "hash-rot-2")
		if err := e.tokens.Rotate(ctx, owner.ID, old.ID, next); err != nil {
			t.Fatalf("Rotate: %v", err)
		}
		gotOld, _ := e.tokens.FindByHash(ctx, "hash-rot-1")
		if !gotOld.Revoked() || gotOld.ReplacedByID == nil || *gotOld.ReplacedByID != next.ID {
			t.Fatalf("token viejo = %+v, want revocado y reemplazado por la nueva", gotOld)
		}
		if _, err := e.tokens.FindByHash(ctx, "hash-rot-2"); err != nil {
			t.Fatalf("la fila nueva no se insertó: %v", err)
		}
	})

	t.Run("segunda rotación del mismo token no escribe nada", func(t *testing.T) {
		old := e.newToken(owner.ID, family, "hash-dup-1")
		if err := e.tokens.Insert(ctx, old); err != nil {
			t.Fatalf("Insert: %v", err)
		}
		before := e.countTokens(owner.ID)
		if err := e.tokens.Rotate(ctx, owner.ID, old.ID, e.newToken(owner.ID, family, "hash-dup-2")); err != nil {
			t.Fatalf("primera rotación: %v", err)
		}
		err := e.tokens.Rotate(ctx, owner.ID, old.ID, e.newToken(owner.ID, family, "hash-dup-3"))
		if !errors.Is(err, identidad.ErrAlreadyRotated) {
			t.Fatalf("segunda rotación err = %v, want ErrAlreadyRotated", err)
		}
		// before ya incluye la fila vieja: la primera rotación suma una, la segunda no suma ninguna.
		if got := e.countTokens(owner.ID); got != before+1 {
			t.Fatalf("filas = %d, want %d (la segunda no insertó)", got, before+1)
		}
	})

	t.Run("rotación con hash repetido falla y deshace la revocación", func(t *testing.T) {
		old := e.newToken(owner.ID, family, "hash-atom-1")
		if err := e.tokens.Insert(ctx, old); err != nil {
			t.Fatalf("Insert: %v", err)
		}
		clash := e.newToken(owner.ID, family, "hash-atom-1")
		if err := e.tokens.Rotate(ctx, owner.ID, old.ID, clash); err == nil {
			t.Fatal("Rotate con token_hash repetido debía fallar")
		}
		got, _ := e.tokens.FindByHash(ctx, "hash-atom-1")
		if got.Revoked() {
			t.Fatal("el token viejo quedó revocado aunque la transacción falló")
		}
	})

	// Rotaciones simultáneas del mismo token: el UPDATE condicional deja ganar a una sola (ADR-0004 §6).
	t.Run("rotaciones concurrentes del mismo token: una gana y el resto da ErrAlreadyRotated", func(t *testing.T) {
		old := e.newToken(owner.ID, family, "hash-race-old")
		if err := e.tokens.Insert(ctx, old); err != nil {
			t.Fatalf("Insert: %v", err)
		}
		const racers = 8
		start := make(chan struct{})
		results := make(chan error, racers)
		for i := range racers {
			next := e.newToken(owner.ID, family, fmt.Sprintf("hash-race-%d", i))
			go func() {
				<-start
				results <- e.tokens.Rotate(ctx, owner.ID, old.ID, next)
			}()
		}
		close(start)
		wins, lost := 0, 0
		for range racers {
			switch err := <-results; {
			case err == nil:
				wins++
			case errors.Is(err, identidad.ErrAlreadyRotated):
				lost++
			default:
				t.Fatalf("Rotate concurrente err = %v", err)
			}
		}
		if wins != 1 || lost != racers-1 {
			t.Fatalf("ganadoras = %d, perdedoras = %d; want 1 y %d", wins, lost, racers-1)
		}
	})

	t.Run("rotación de otro usuario no toca la fila (ownership)", func(t *testing.T) {
		old := e.newToken(owner.ID, family, "hash-own-1")
		if err := e.tokens.Insert(ctx, old); err != nil {
			t.Fatalf("Insert: %v", err)
		}
		err := e.tokens.Rotate(ctx, other.ID, old.ID, e.newToken(other.ID, family, "hash-own-2"))
		if !errors.Is(err, identidad.ErrAlreadyRotated) {
			t.Fatalf("Rotate ajeno err = %v, want ErrAlreadyRotated", err)
		}
		got, _ := e.tokens.FindByHash(ctx, "hash-own-1")
		if got.Revoked() {
			t.Fatal("el token del dueño fue revocado por otro usuario")
		}
	})

	t.Run("RevokeFamily solo toca la familia y el usuario indicados, y es idempotente", func(t *testing.T) {
		mine := e.newID()
		a := e.newToken(owner.ID, mine, "hash-fam-a")
		b := e.newToken(owner.ID, mine, "hash-fam-b")
		foreign := e.newToken(other.ID, mine, "hash-fam-other")
		for _, tok := range []identidad.RefreshToken{a, b, foreign} {
			if err := e.tokens.Insert(ctx, tok); err != nil {
				t.Fatalf("Insert: %v", err)
			}
		}
		if err := e.tokens.RevokeFamily(ctx, owner.ID, mine); err != nil {
			t.Fatalf("RevokeFamily: %v", err)
		}
		if err := e.tokens.RevokeFamily(ctx, owner.ID, mine); err != nil {
			t.Fatalf("RevokeFamily repetido: %v", err)
		}
		for _, h := range []string{"hash-fam-a", "hash-fam-b"} {
			got, _ := e.tokens.FindByHash(ctx, h)
			if !got.Revoked() {
				t.Fatalf("%s no quedó revocado", h)
			}
		}
		if got, _ := e.tokens.FindByHash(ctx, "hash-fam-other"); got.Revoked() {
			t.Fatal("RevokeFamily revocó la fila de otro usuario")
		}
	})

	t.Run("FindActive devuelve el vigente de la familia del usuario", func(t *testing.T) {
		mine := e.newID()
		old := e.newToken(owner.ID, mine, "hash-active-1")
		if err := e.tokens.Insert(ctx, old); err != nil {
			t.Fatalf("Insert: %v", err)
		}
		next := e.newToken(owner.ID, mine, "hash-active-2")
		if err := e.tokens.Rotate(ctx, owner.ID, old.ID, next); err != nil {
			t.Fatalf("Rotate: %v", err)
		}
		got, err := e.tokens.FindActive(ctx, owner.ID, mine)
		if err != nil || got.ID != next.ID {
			t.Fatalf("FindActive = %+v, %v; want la fila nueva", got, err)
		}
		if _, err := e.tokens.FindActive(ctx, other.ID, mine); !errors.Is(err, identidad.ErrNotFound) {
			t.Fatalf("FindActive ajeno err = %v, want ErrNotFound", err)
		}
		if err := e.tokens.RevokeFamily(ctx, owner.ID, mine); err != nil {
			t.Fatalf("RevokeFamily: %v", err)
		}
		if _, err := e.tokens.FindActive(ctx, owner.ID, mine); !errors.Is(err, identidad.ErrNotFound) {
			t.Fatalf("FindActive tras revocar err = %v, want ErrNotFound", err)
		}
	})

	t.Run("borrar la cuenta borra sus refresh (cascada)", func(t *testing.T) {
		doomed := e.newUser(identidad.RoleMember)
		if err := e.tokens.Insert(ctx, e.newToken(doomed.ID, e.newID(), "hash-cascade")); err != nil {
			t.Fatalf("Insert: %v", err)
		}
		e.deleteUser(doomed.ID)
		if n := e.countTokens(doomed.ID); n != 0 {
			t.Fatalf("refresh tras borrar la cuenta = %d, want 0", n)
		}
	})
}

// PATCH /me guarda la zona y la cuenta la devuelve (RN-34). Sin fila, identidad.ErrNotFound.
func TestUserUpdateTimezone(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	u := e.newUser(identidad.RoleMember)

	got, err := e.users.UpdateTimezone(ctx, u.ID, "Europe/Madrid")
	if err != nil || got.Timezone != "Europe/Madrid" || got.Email != u.Email {
		t.Fatalf("UpdateTimezone = %+v, %v; want la cuenta con Europe/Madrid", got, err)
	}
	again, err := e.users.FindByID(ctx, u.ID)
	if err != nil || again.Timezone != "Europe/Madrid" {
		t.Fatalf("FindByID tras UpdateTimezone = %+v, %v; want Europe/Madrid", again, err)
	}
	if _, err := e.users.UpdateTimezone(ctx, e.newID(), "UTC"); !errors.Is(err, identidad.ErrNotFound) {
		t.Fatalf("UpdateTimezone sin fila: err = %v, want ErrNotFound", err)
	}
}
