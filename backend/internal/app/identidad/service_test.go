package identidad

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/clock"
)

const (
	userA   = "user-a"
	familyX = "family-x"
	goodPw  = "contraseña-de-prueba"
	email   = "dueno@kaizen.test"
)

func TestNewServiceHashError(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.hasher.hashErr = errBoom
	_, err := NewService(f.users, f.tokens, f.hasher, f.issuer, fakeTokenHasher{}, f.gen, f.ids, clock.Fake{T: now})
	if !errors.Is(err, errBoom) {
		t.Fatalf("NewService err = %v, want errBoom", err)
	}
}

func TestLogin(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		email    string
		password string
		setup    func(f *fixture)
		wantErr  error
	}{
		{
			name:     "credenciales válidas",
			email:    "  Dueno@Kaizen.Test ",
			password: goodPw,
			setup:    func(f *fixture) { f.seedUser(userA, email, goodPw, identidad.RoleAdmin, identidad.StatusActive) },
		},
		{name: "email inválido no toca la base", email: "sin-arroba", password: goodPw, wantErr: identidad.ErrInvalidEmail},
		{
			name:     "usuario inexistente da error genérico",
			email:    email,
			password: goodPw,
			wantErr:  identidad.ErrInvalidCredentials,
		},
		{
			name:     "contraseña incorrecta",
			email:    email,
			password: "otra-contraseña-x",
			setup:    func(f *fixture) { f.seedUser(userA, email, goodPw, identidad.RoleMember, identidad.StatusActive) },
			wantErr:  identidad.ErrInvalidCredentials,
		},
		{
			name:     "cuenta disabled con contraseña correcta da el mismo error",
			email:    email,
			password: goodPw,
			setup:    func(f *fixture) { f.seedUser(userA, email, goodPw, identidad.RoleMember, identidad.StatusDisabled) },
			wantErr:  identidad.ErrInvalidCredentials,
		},
		{
			name:     "error al buscar usuario",
			email:    email,
			password: goodPw,
			setup:    func(f *fixture) { f.users.findByEmailErr = errBoom },
			wantErr:  errBoom,
		},
		{
			name:     "error al verificar contraseña",
			email:    email,
			password: goodPw,
			setup: func(f *fixture) {
				f.seedUser(userA, email, goodPw, identidad.RoleAdmin, identidad.StatusActive)
				f.hasher.verifyErr = errBoom
			},
			wantErr: errBoom,
		},
		{
			name:     "error al verificar el señuelo",
			email:    email,
			password: goodPw,
			setup:    func(f *fixture) { f.hasher.verifyErr = errBoom },
			wantErr:  errBoom,
		},
		{
			name:     "error al registrar último login",
			email:    email,
			password: goodPw,
			setup: func(f *fixture) {
				f.seedUser(userA, email, goodPw, identidad.RoleAdmin, identidad.StatusActive)
				f.users.lastLoginErr = errBoom
			},
			wantErr: errBoom,
		},
		{
			name:     "error al generar el id de la familia",
			email:    email,
			password: goodPw,
			setup: func(f *fixture) {
				f.seedUser(userA, email, goodPw, identidad.RoleAdmin, identidad.StatusActive)
				f.ids.err = errBoom
			},
			wantErr: errBoom,
		},
		{
			name:     "error al generar el refresh token",
			email:    email,
			password: goodPw,
			setup: func(f *fixture) {
				f.seedUser(userA, email, goodPw, identidad.RoleAdmin, identidad.StatusActive)
				f.gen.err = errBoom
			},
			wantErr: errBoom,
		},
		{
			name:     "error al insertar el refresh",
			email:    email,
			password: goodPw,
			setup: func(f *fixture) {
				f.seedUser(userA, email, goodPw, identidad.RoleAdmin, identidad.StatusActive)
				f.tokens.insertErr = errBoom
			},
			wantErr: errBoom,
		},
		{
			name:     "error al emitir el access token",
			email:    email,
			password: goodPw,
			setup: func(f *fixture) {
				f.seedUser(userA, email, goodPw, identidad.RoleAdmin, identidad.StatusActive)
				f.issuer.err = errBoom
			},
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			if tt.setup != nil {
				tt.setup(f)
			}
			got, err := f.svc.Login(context.Background(), tt.email, tt.password, "agente")
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Login err = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Login: %v", err)
			}
			if got.AccessToken != "jwt:user-a:admin" || got.ExpiresIn != 15*time.Minute {
				t.Fatalf("access = %q ttl %s", got.AccessToken, got.ExpiresIn)
			}
			if !got.FamilyExpiresAt.Equal(now.Add(identidad.FamilyLifetime)) {
				t.Fatalf("FamilyExpiresAt = %s, want 30 días desde el login", got.FamilyExpiresAt)
			}
			row, ok := f.tokens.rows["id-2"]
			if !ok || row.TokenHash != "h:"+got.RefreshToken || row.FamilyID != "id-1" || row.UserAgent != "agente" {
				t.Fatalf("fila de refresh = %+v (ok=%v), no coincide con la sesión", row, ok)
			}
			if f.users.byID[userA].LastLoginAt == nil {
				t.Fatalf("last_login_at no se registró")
			}
		})
	}
}

// El user agent se guarda truncado a 256 bytes.
func TestLoginTruncatesUserAgent(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.seedUser(userA, email, goodPw, identidad.RoleAdmin, identidad.StatusActive)
	if _, err := f.svc.Login(context.Background(), email, goodPw, strings.Repeat("a", 300)); err != nil {
		t.Fatalf("Login: %v", err)
	}
	if got := len(f.tokens.rows["id-2"].UserAgent); got != 256 {
		t.Fatalf("user agent guardado = %d bytes, want 256", got)
	}
}

func TestLoginUnknownUserVerifiesDecoy(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	_, err := f.svc.Login(context.Background(), email, goodPw, "")
	if !errors.Is(err, identidad.ErrInvalidCredentials) {
		t.Fatalf("err = %v, want ErrInvalidCredentials", err)
	}
	if len(f.hasher.verified) != 1 || f.hasher.verified[0] != f.svc.decoy {
		t.Fatalf("verificaciones = %v, want una contra el señuelo", f.hasher.verified)
	}
}

func TestRefresh(t *testing.T) {
	t.Parallel()
	future := now.Add(time.Hour)
	past := now.Add(-time.Second)
	revoked := now.Add(-time.Minute)
	tests := []struct {
		name       string
		raw        string
		setup      func(f *fixture)
		wantErr    error
		wantRevoke bool // la familia queda revocada tras el intento
	}{
		{
			name: "rota el token vigente",
			raw:  "r1",
			setup: func(f *fixture) {
				f.seedUser(userA, email, goodPw, identidad.RoleMember, identidad.StatusActive)
				f.seedToken("r1", userA, familyX, future, nil)
			},
		},
		{name: "token desconocido", raw: "nope", wantErr: identidad.ErrInvalidRefresh},
		{
			name:    "error al buscar el token",
			raw:     "r1",
			setup:   func(f *fixture) { f.tokens.findErr = errBoom },
			wantErr: errBoom,
		},
		{
			name: "token revocado revoca la familia (reuso)",
			raw:  "r1",
			setup: func(f *fixture) {
				f.seedUser(userA, email, goodPw, identidad.RoleMember, identidad.StatusActive)
				f.seedToken("r1", userA, familyX, future, &revoked)
				f.seedToken("r2", userA, familyX, future, nil)
			},
			wantErr:    identidad.ErrInvalidRefresh,
			wantRevoke: true,
		},
		{
			name: "error al revocar la familia por reuso",
			raw:  "r1",
			setup: func(f *fixture) {
				f.seedUser(userA, email, goodPw, identidad.RoleMember, identidad.StatusActive)
				f.seedToken("r1", userA, familyX, future, &revoked)
				f.seedToken("r2", userA, familyX, future, nil)
				f.tokens.revokeErr = errBoom
			},
			wantErr: errBoom,
		},
		{
			name: "token vencido no revoca la familia",
			raw:  "r1",
			setup: func(f *fixture) {
				f.seedUser(userA, email, goodPw, identidad.RoleMember, identidad.StatusActive)
				f.seedToken("r1", userA, familyX, past, nil)
			},
			wantErr: identidad.ErrInvalidRefresh,
		},
		{
			name: "usuario inexistente",
			raw:  "r1",
			setup: func(f *fixture) {
				f.seedToken("r1", userA, familyX, future, nil)
			},
			wantErr: identidad.ErrInvalidRefresh,
		},
		{
			name: "error al buscar usuario",
			raw:  "r1",
			setup: func(f *fixture) {
				f.seedToken("r1", userA, familyX, future, nil)
				f.users.findByIDErr = errBoom
			},
			wantErr: errBoom,
		},
		{
			name: "cuenta disabled revoca la familia",
			raw:  "r1",
			setup: func(f *fixture) {
				f.seedUser(userA, email, goodPw, identidad.RoleMember, identidad.StatusDisabled)
				f.seedToken("r1", userA, familyX, future, nil)
			},
			wantErr:    identidad.ErrInvalidRefresh,
			wantRevoke: true,
		},
		{
			name: "carrera perdida en todos los intentos no revoca",
			raw:  "r1",
			setup: func(f *fixture) {
				f.seedUser(userA, email, goodPw, identidad.RoleMember, identidad.StatusActive)
				f.seedToken("r1", userA, familyX, future, nil)
				f.tokens.races = maxRefreshAttempts
			},
			wantErr: identidad.ErrAlreadyRotated,
		},
		{
			name: "revocado por logout dentro de la ventana no renueva",
			raw:  "r1",
			setup: func(f *fixture) {
				f.seedUser(userA, email, goodPw, identidad.RoleMember, identidad.StatusActive)
				f.seedToken("r1", userA, familyX, future, nil)
				if err := f.svc.Logout(context.Background(), "r1"); err != nil {
					panic(err)
				}
			},
			wantErr:    identidad.ErrInvalidRefresh,
			wantRevoke: true,
		},
		{
			name: "error al buscar el vigente",
			raw:  "r1",
			setup: func(f *fixture) {
				f.seedToken("r1", userA, familyX, future, &now)
				f.seedToken("r2", userA, familyX, future, nil)
				f.tokens.activeErr = errBoom
			},
			wantErr: errBoom,
		},
		{
			name: "error inesperado al rotar",
			raw:  "r1",
			setup: func(f *fixture) {
				f.seedUser(userA, email, goodPw, identidad.RoleMember, identidad.StatusActive)
				f.seedToken("r1", userA, familyX, future, nil)
				f.tokens.rotateErr = errBoom
			},
			wantErr: errBoom,
		},
		{
			name: "error al generar el refresh nuevo",
			raw:  "r1",
			setup: func(f *fixture) {
				f.seedUser(userA, email, goodPw, identidad.RoleMember, identidad.StatusActive)
				f.seedToken("r1", userA, familyX, future, nil)
				f.gen.err = errBoom
			},
			wantErr: errBoom,
		},
		{
			name: "error al generar el id de la fila nueva",
			raw:  "r1",
			setup: func(f *fixture) {
				f.seedUser(userA, email, goodPw, identidad.RoleMember, identidad.StatusActive)
				f.seedToken("r1", userA, familyX, future, nil)
				f.ids.err = errBoom
			},
			wantErr: errBoom,
		},
		{
			name: "error al emitir el access token",
			raw:  "r1",
			setup: func(f *fixture) {
				f.seedUser(userA, email, goodPw, identidad.RoleMember, identidad.StatusActive)
				f.seedToken("r1", userA, familyX, future, nil)
				f.issuer.err = errBoom
			},
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			if tt.setup != nil {
				tt.setup(f)
			}
			got, err := f.svc.Refresh(context.Background(), tt.raw, "agente")
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Refresh err = %v, want %v", err, tt.wantErr)
				}
				if tt.wantRevoke && !familyRevoked(f, familyX) {
					t.Fatalf("la familia debía quedar revocada")
				}
				if !tt.wantRevoke && familyRevoked(f, familyX) {
					t.Fatalf("la familia no debía revocarse")
				}
				return
			}
			if err != nil {
				t.Fatalf("Refresh: %v", err)
			}
			if got.AccessToken == "" || got.RefreshToken == "" || got.RefreshToken == tt.raw {
				t.Fatalf("sesión incompleta: %+v", got)
			}
			old := f.tokens.rows["tok-"+tt.raw]
			if old.RevokedAt == nil || old.ReplacedByID == nil {
				t.Fatalf("token viejo no quedó rotado: %+v", old)
			}
			nxt := f.tokens.rows[*old.ReplacedByID]
			if nxt.FamilyID != familyX || !nxt.ExpiresAt.Equal(future) || nxt.TokenHash != "h:"+got.RefreshToken {
				t.Fatalf("fila nueva = %+v, want misma familia y vencimiento heredado", nxt)
			}
			if !got.FamilyExpiresAt.Equal(future) {
				t.Fatalf("FamilyExpiresAt = %s, want %s (no se extiende)", got.FamilyExpiresAt, future)
			}
		})
	}
}

// Dentro de la ventana de gracia el token viejo renueva y la familia queda con un solo token vivo (ADR-0026).
func TestRefreshGrace(t *testing.T) {
	t.Parallel()
	future := now.Add(time.Hour)
	inside := now.Add(-identidad.RotationGrace)
	tests := []struct {
		name      string
		revokedAt *time.Time // nil: r1 está vigente
		races     int
		times     int // veces que se presenta r1
	}{
		{name: "reuso dentro de la ventana", revokedAt: &inside, times: 1},
		{name: "el mismo token viejo varias veces", times: 4},
		{name: "carrera perdida una vez", races: 1, times: 1},
		{name: "carrera perdida dos veces", races: 2, times: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.seedUser(userA, email, goodPw, identidad.RoleMember, identidad.StatusActive)
			f.seedToken("r1", userA, familyX, future, tt.revokedAt)
			if tt.revokedAt != nil {
				f.seedToken("r2", userA, familyX, future, nil)
			}
			f.tokens.races = tt.races
			for range tt.times {
				got, err := f.svc.Refresh(context.Background(), "r1", "agente")
				if err != nil {
					t.Fatalf("Refresh: %v", err)
				}
				live, err := f.tokens.FindActive(context.Background(), userA, familyX)
				if err != nil || live.TokenHash != "h:"+got.RefreshToken {
					t.Fatalf("vigente = %+v, %v; want el recién emitido", live, err)
				}
				alive := 0
				for _, row := range f.tokens.rows {
					if !row.Revoked() {
						alive++
					}
				}
				if alive != 1 {
					t.Fatalf("tokens vivos = %d, want 1", alive)
				}
			}
		})
	}
}

func TestLogout(t *testing.T) {
	t.Parallel()
	future := now.Add(time.Hour)
	revokedAt := now.Add(-time.Minute)
	tests := []struct {
		name    string
		raw     string
		setup   func(f *fixture)
		wantErr error
		revoked bool
		sibling string // fila hermana que también debe quedar revocada
	}{
		{
			name: "revoca la familia de la cookie",
			raw:  "r1",
			setup: func(f *fixture) {
				f.seedToken("r1", userA, familyX, future, nil)
				f.seedToken("r2", userA, familyX, future, nil)
			},
			revoked: true,
		},
		{
			name: "token ya revocado con hermano activo revoca la familia",
			raw:  "r1",
			setup: func(f *fixture) {
				f.seedToken("r1", userA, familyX, future, &revokedAt)
				f.seedToken("r2", userA, familyX, future, nil)
			},
			revoked: true,
			sibling: "r2",
		},
		{name: "cookie desconocida responde sin error", raw: "nope"},
		{
			name:    "error al buscar el token",
			raw:     "r1",
			setup:   func(f *fixture) { f.tokens.findErr = errBoom },
			wantErr: errBoom,
		},
		{
			name: "error al revocar",
			raw:  "r1",
			setup: func(f *fixture) {
				f.seedToken("r1", userA, familyX, future, nil)
				f.tokens.revokeErr = errBoom
			},
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			if tt.setup != nil {
				tt.setup(f)
			}
			err := f.svc.Logout(context.Background(), tt.raw)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Logout err = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Logout: %v", err)
			}
			if familyRevoked(f, familyX) != tt.revoked {
				t.Fatalf("familia revocada = %v, want %v", !tt.revoked, tt.revoked)
			}
			if tt.sibling != "" && !f.tokens.rows["tok-"+tt.sibling].Revoked() {
				t.Fatalf("la fila hermana %s debía quedar revocada", tt.sibling)
			}
		})
	}
}

func TestMe(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.seedUser(userA, email, goodPw, identidad.RoleAdmin, identidad.StatusActive)

	u, err := f.svc.Me(context.Background(), userA)
	if err != nil || u.Email != email {
		t.Fatalf("Me = %+v, %v", u, err)
	}
	if _, err := f.svc.Me(context.Background(), "otro"); !errors.Is(err, identidad.ErrNotFound) {
		t.Fatalf("Me(otro) err = %v, want ErrNotFound", err)
	}
	f.users.findByIDErr = errBoom
	if _, err := f.svc.Me(context.Background(), userA); !errors.Is(err, errBoom) {
		t.Fatalf("Me con error de base err = %v, want errBoom", err)
	}
}

// PATCH /me guarda la zona IANA y devuelve la cuenta. Una zona que no carga no llega a la base (RN-34).
func TestUpdateTimezone(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.seedUser(userA, email, goodPw, identidad.RoleAdmin, identidad.StatusActive)
	ctx := context.Background()

	u, err := f.svc.UpdateTimezone(ctx, userA, "Europe/Madrid")
	if err != nil || u.Timezone != "Europe/Madrid" || f.users.byID[userA].Timezone != "Europe/Madrid" {
		t.Fatalf("UpdateTimezone = %+v, %v; want Europe/Madrid guardada", u, err)
	}
	for _, bad := range []string{"", "Local", "Mars/Olympus"} {
		if _, err := f.svc.UpdateTimezone(ctx, userA, bad); !errors.Is(err, identidad.ErrInvalidTimezone) {
			t.Fatalf("UpdateTimezone(%q) err = %v, want ErrInvalidTimezone", bad, err)
		}
	}
	if f.users.byID[userA].Timezone != "Europe/Madrid" {
		t.Fatalf("una zona inválida cambió la guardada: %q", f.users.byID[userA].Timezone)
	}
	if _, err := f.svc.UpdateTimezone(ctx, "otro", "UTC"); !errors.Is(err, identidad.ErrNotFound) {
		t.Fatalf("UpdateTimezone(otro) err = %v, want ErrNotFound", err)
	}
	f.users.updateTZErr = errBoom
	if _, err := f.svc.UpdateTimezone(ctx, userA, "UTC"); !errors.Is(err, errBoom) {
		t.Fatalf("UpdateTimezone con error de base err = %v, want errBoom", err)
	}
}

// familyRevoked indica si todas las filas de la familia están revocadas.
func familyRevoked(f *fixture, familyID string) bool {
	found := false
	for _, t := range f.tokens.rows {
		if t.FamilyID != familyID {
			continue
		}
		found = true
		if !t.Revoked() {
			return false
		}
	}
	return found
}
