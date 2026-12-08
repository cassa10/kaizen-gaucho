package identidad

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
)

func newAdminFixture(t *testing.T) (*fixture, *Admin) {
	t.Helper()
	f := newFixture(t)
	return f, NewAdmin(f.users, f.hasher, f.ids)
}

func TestCreateAdmin(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		email   string
		display string
		pass    string
		setup   func(f *fixture)
		wantErr error
	}{
		{name: "crea el admin", email: " Dueno@Kaizen.Test", display: "  Ana  ", pass: goodPw},
		{name: "email inválido", email: "nope", display: "Ana", pass: goodPw, wantErr: identidad.ErrInvalidEmail},
		{name: "contraseña corta", email: email, display: "Ana", pass: "corta", wantErr: identidad.ErrPasswordPolicy},
		{name: "nombre vacío", email: email, display: "  ", pass: goodPw, wantErr: identidad.ErrInvalidDisplayName},
		{name: "nombre de más de 100 puntos de código", email: email, display: strings.Repeat("a", 101), pass: goodPw, wantErr: identidad.ErrDisplayNameTooLong},
		{
			name:    "ya existe un admin",
			email:   email,
			display: "Ana",
			pass:    goodPw,
			setup: func(f *fixture) {
				f.seedUser(userA, "otro@kaizen.test", goodPw, identidad.RoleAdmin, identidad.StatusActive)
			},
			wantErr: identidad.ErrAdminExists,
		},
		{
			name:    "error al consultar admin",
			email:   email,
			display: "Ana",
			pass:    goodPw,
			setup:   func(f *fixture) { f.users.existsErr = errBoom },
			wantErr: errBoom,
		},
		{
			name:    "error al hashear",
			email:   email,
			display: "Ana",
			pass:    goodPw,
			setup:   func(f *fixture) { f.hasher.hashErr = errBoom },
			wantErr: errBoom,
		},
		{
			name:    "error al generar id",
			email:   email,
			display: "Ana",
			pass:    goodPw,
			setup:   func(f *fixture) { f.ids.err = errBoom },
			wantErr: errBoom,
		},
		{
			name:    "email ya registrado",
			email:   email,
			display: "Ana",
			pass:    goodPw,
			setup:   func(f *fixture) { f.users.createErr = identidad.ErrEmailTaken },
			wantErr: identidad.ErrEmailTaken,
		},
		{
			name:    "error al insertar",
			email:   email,
			display: "Ana",
			pass:    goodPw,
			setup:   func(f *fixture) { f.users.createErr = errBoom },
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f, admin := newAdminFixture(t)
			if tt.setup != nil {
				tt.setup(f)
			}
			id, err := admin.CreateAdmin(context.Background(), tt.email, tt.display, tt.pass)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("CreateAdmin err = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("CreateAdmin: %v", err)
			}
			u := f.users.byID[id]
			if u.Email != email || u.DisplayName != "Ana" || u.Role != identidad.RoleAdmin || u.Status != identidad.StatusActive {
				t.Fatalf("usuario creado = %+v", u)
			}
			if u.PasswordHash != "hash:"+goodPw {
				t.Fatalf("la contraseña no se guardó hasheada")
			}
		})
	}
}
