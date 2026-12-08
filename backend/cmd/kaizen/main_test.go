package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/cassa10/kaizen-gaucho/backend/internal/adapters/crypto"
	"github.com/cassa10/kaizen-gaucho/backend/internal/app/identidad"
	domain "github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/ids"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

// sentinel es una contraseña de prueba que ningún error ni salida puede repetir.
const sentinel = "hunter2-centinela-largo"

func TestRun(t *testing.T) {
	t.Parallel()
	noEnv := func(string) (string, bool) { return "", false }
	tests := []struct {
		name    string
		args    []string
		lookup  func(string) (string, bool)
		wantErr bool
	}{
		{name: "subcomando desconocido", args: []string{"admin", "create"}, lookup: noEnv, wantErr: true},
		{name: "sin argumentos", args: nil, lookup: noEnv, wantErr: true},
		{name: "migrate up sin URL", args: []string{"migrate", "up"}, lookup: noEnv, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := run(tt.args, tt.lookup, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}); (err != nil) != tt.wantErr {
				t.Fatalf("run() err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestAdminCreateRejectsWithoutEchoingSecret(t *testing.T) {
	t.Parallel()
	env := func(string) (string, bool) { return "postgres://kaizen_app@127.0.0.1:1/kaizen", true }
	tests := []struct {
		name string
		args []string
	}{
		{name: "contraseña como argumento posicional", args: []string{"admin", "create", sentinel, "--email", "a@b.test", "--display-name", "Ana"}},
		{name: "contraseña en flag --password", args: []string{"admin", "create", "--email", "a@b.test", "--display-name", "Ana", "--password", sentinel}},
		{name: "contraseña en flag --password=valor", args: []string{"admin", "create", "--password=" + sentinel, "--email", "a@b.test", "--display-name", "Ana"}},
		{name: "contraseña como valor de --if-missing", args: []string{"admin", "create", "--if-missing=" + sentinel, "--email", "a@b.test", "--display-name", "Ana"}},
		{name: "contraseña después de --", args: []string{"admin", "create", "--email", "a@b.test", "--display-name", "Ana", "--", sentinel}},
		{name: "flag --email sin valor", args: []string{"admin", "create", "--display-name", "Ana", "--email"}},
		{name: "falta --email", args: []string{"admin", "create", "--display-name", "Ana"}},
		{name: "falta --display-name", args: []string{"admin", "create", "--email", "a@b.test"}},
		{name: "nombre solo con espacios", args: []string{"admin", "create", "--email", "a@b.test", "--display-name", "   "}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var stdout bytes.Buffer
			err := run(tt.args, env, strings.NewReader(sentinel+"\n"), &stdout, &bytes.Buffer{})
			if err == nil {
				t.Fatal("run() debía fallar")
			}
			if strings.Contains(err.Error(), sentinel) || strings.Contains(stdout.String(), sentinel) {
				t.Fatalf("la contraseña apareció en el error (%q) o en la salida (%q)", err, stdout.String())
			}
		})
	}
}

// fakeUsers simula la tabla users: ExistsAdmin responde según exists, y Create anota si llegó a insertar.
type fakeUsers struct {
	outbound.UserRepository // nil: el alta solo usa ExistsAdmin y Create
	exists                  bool
	created                 bool
}

func (f *fakeUsers) ExistsAdmin(context.Context) (bool, error) { return f.exists, nil }

func (f *fakeUsers) Create(context.Context, domain.User) error {
	f.created = true
	return nil
}

// withUsers cambia openAdmin por un caso de uso sobre users mientras dura el test. Sin t.Parallel: cambia una variable global.
func withUsers(t *testing.T, users *fakeUsers) {
	t.Helper()
	original := openAdmin
	t.Cleanup(func() { openAdmin = original })
	openAdmin = func(context.Context, string) (*identidad.Admin, func(), error) {
		return identidad.NewAdmin(users, crypto.PasswordHasher{}, ids.Generator{}), func() {}, nil
	}
}

// Con --if-missing, un admin existente sale sin error y sin escribir; sin el flag sigue fallando con ErrAdminExists. Sin t.Parallel: usa withUsers.
func TestAdminCreateIfMissing(t *testing.T) {
	env := func(string) (string, bool) { return "postgres://kaizen_app@127.0.0.1:1/kaizen", true }
	tests := []struct {
		name        string
		ifMissing   bool
		exists      bool
		wantErr     error
		wantOut     string
		wantCreated bool
	}{
		{name: "con --if-missing y sin admin crea el admin", ifMissing: true, wantOut: "admin creado: ", wantCreated: true},
		{name: "con --if-missing y admin existente sale 0 sin tocar nada", ifMissing: true, exists: true, wantOut: "ya existe un admin: no se crea otro\n"},
		{name: "sin --if-missing y admin existente falla con ErrAdminExists", exists: true, wantErr: domain.ErrAdminExists},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			users := &fakeUsers{exists: tt.exists}
			withUsers(t, users)
			args := []string{"admin", "create", "--email", "a@b.test", "--display-name", "Ana"}
			if tt.ifMissing {
				args = append(args, "--if-missing")
			}
			var stdout bytes.Buffer
			err := run(args, env, strings.NewReader(sentinel+"\n"), &stdout, &bytes.Buffer{})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if got := stdout.String(); !strings.HasPrefix(got, tt.wantOut) || (tt.wantErr != nil && got != "") {
				t.Fatalf("stdout = %q, want prefijo %q", got, tt.wantOut)
			}
			if users.created != tt.wantCreated {
				t.Fatalf("Create llamado = %v, want %v", users.created, tt.wantCreated)
			}
		})
	}
}

func TestAdminCreateNeedsDatabaseURL(t *testing.T) {
	t.Parallel()
	noEnv := func(string) (string, bool) { return "", false }
	err := run([]string{"admin", "create", "--email", "a@b.test", "--display-name", "Ana"}, noEnv, strings.NewReader(sentinel), &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || strings.Contains(err.Error(), sentinel) {
		t.Fatalf("err = %v, want error de KAIZEN_DATABASE_URL", err)
	}
}

// Una contraseña fuera de política falla antes de tocar la base y sin repetirla.
func TestAdminCreatePasswordPolicyNoEcho(t *testing.T) {
	t.Parallel()
	env := func(string) (string, bool) { return "postgres://kaizen_app@127.0.0.1:1/kaizen", true }
	var stdout bytes.Buffer
	err := run([]string{"admin", "create", "--email", "a@b.test", "--display-name", "Ana"}, env, strings.NewReader("corta\n"), &stdout, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "política") {
		t.Fatalf("err = %v, want error de política de contraseña", err)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want vacío", stdout.String())
	}
}

// dsnSecret es la contraseña del DSN de prueba: ningún error puede repetirla.
const dsnSecret = "dsn-secreto-centinela"

// Sin una base disponible, el alta falla con error de conexión y tampoco repite la contraseña (ni la del stdin ni la del DSN).
func TestAdminCreateDatabaseDownNoEcho(t *testing.T) {
	t.Parallel()
	env := func(string) (string, bool) {
		return "postgres://kaizen_app:" + dsnSecret + "@127.0.0.1:1/kaizen?sslmode=disable", true
	}
	err := run([]string{"admin", "create", "--email", "a@b.test", "--display-name", "Ana"}, env, strings.NewReader(sentinel+"\n"), &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil {
		t.Fatal("run() debía fallar sin base")
	}
	if strings.Contains(err.Error(), sentinel) || strings.Contains(err.Error(), dsnSecret) {
		t.Fatalf("el error repite una contraseña: %v", err)
	}
}

// Un DSN que no se puede parsear (url.Parse incluye la URL en su error) no filtra la contraseña.
func TestAdminCreateBadDSNNoEcho(t *testing.T) {
	t.Parallel()
	env := func(string) (string, bool) {
		return "postgres://kaizen_app:" + dsnSecret + "@[::1/kaizen", true
	}
	err := run([]string{"admin", "create", "--email", "a@b.test", "--display-name", "Ana"}, env, strings.NewReader(sentinel+"\n"), &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil {
		t.Fatal("run() debía fallar con DSN mal formada")
	}
	if strings.Contains(err.Error(), dsnSecret) {
		t.Fatalf("el error repite la contraseña del DSN: %v", err)
	}
}

func TestReadPassword(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "fin de línea LF", in: "abc\n", want: "abc"},
		{name: "fin de línea CRLF", in: "abc\r\n", want: "abc"},
		{name: "sin fin de línea", in: "abc", want: "abc"},
		{name: "solo toma la primera línea", in: "abc\nresto\n", want: "abc"},
		{name: "línea de 1023 bytes con fin de línea entra en el límite", in: strings.Repeat("a", 1023) + "\n", want: strings.Repeat("a", 1023)},
		{name: "UTF-8 válido con ñ", in: "contraseña\n", want: "contraseña"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := readPassword(strings.NewReader(tt.in))
			if err != nil || got != tt.want {
				t.Fatalf("readPassword() = %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

// Una entrada sin fin de línea dentro del límite falla: no se trunca la contraseña en silencio.
func TestReadPasswordOverLimit(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   io.Reader
	}{
		{name: "sin fin de línea por encima del límite", in: strings.NewReader(strings.Repeat("a", maxPasswordInput+1))},
		{name: "flujo sin fin de línea", in: endless{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := readPassword(tt.in)
			if err == nil {
				t.Fatalf("readPassword() devolvió %d bytes sin error, want error", len(got))
			}
		})
	}
}

// endless produce bytes sin cortar: sin límite, readPassword no terminaría nunca.
type endless struct{}

func (endless) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'a'
	}
	return len(p), nil
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("disco roto") }

func TestReadPasswordError(t *testing.T) {
	t.Parallel()
	if _, err := readPassword(failingReader{}); err == nil {
		t.Fatal("readPassword debía propagar el error de lectura")
	}
}

// devEnv arma el entorno del seed: el email de dev (vacío = no definido) y la URL de la base.
func devEnv(email string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		switch key {
		case "KAIZEN_DEV_ADMIN_EMAIL":
			return email, email != ""
		case "KAIZEN_DATABASE_URL":
			return "postgres://kaizen_app@127.0.0.1:1/kaizen", true
		}
		return "", false
	}
}

// noDB cambia openAdmin por uno que falla si el test llega a abrir la base. Sin t.Parallel: cambia una variable global.
func noDB(t *testing.T) {
	t.Helper()
	original := openAdmin
	t.Cleanup(func() { openAdmin = original })
	openAdmin = func(context.Context, string) (*identidad.Admin, func(), error) {
		t.Error("el seed abrió la base")
		return nil, nil, errors.New("base abierta")
	}
}

// Sin KAIZEN_DEV_ADMIN_EMAIL el seed avisa por stderr, sale sin error y no abre la base. Sin t.Parallel: usa noDB.
func TestSeedDevAdminWithoutEmail(t *testing.T) {
	noDB(t)
	var stdout, stderr bytes.Buffer
	if err := run([]string{"admin", "seed-dev"}, devEnv(""), strings.NewReader(sentinel+"\n"), &stdout, &stderr); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if strings.Contains(stderr.String(), sentinel) {
		t.Fatal("la contraseña apareció en stderr")
	}
	if !strings.Contains(stderr.String(), "sin admin dev") || stdout.Len() != 0 {
		t.Fatalf("stderr = %q, stdout = %q; want aviso en stderr y stdout vacío", stderr.String(), stdout.String())
	}
}

// Con email y sin contraseña por stdin el seed falla antes de abrir la base. Sin t.Parallel: usa noDB.
func TestSeedDevAdminWithoutPassword(t *testing.T) {
	noDB(t)
	var stdout, stderr bytes.Buffer
	err := run([]string{"admin", "seed-dev"}, devEnv("dev@kaizen.test"), strings.NewReader("\n"), &stdout, &stderr)
	if err == nil {
		t.Fatal("run() debía fallar sin contraseña")
	}
	if strings.Contains(err.Error(), sentinel) || strings.Contains(stderr.String(), sentinel) {
		t.Fatal("la contraseña apareció en el error o en stderr")
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want vacío", stdout.String())
	}
}

// Con un admin existente el seed sale sin error, avisa y no escribe. Sin t.Parallel: usa withUsers.
func TestSeedDevAdminExistingAdmin(t *testing.T) {
	users := &fakeUsers{exists: true}
	withUsers(t, users)
	var stdout, stderr bytes.Buffer
	if err := run([]string{"admin", "seed-dev"}, devEnv("dev@kaizen.test"), strings.NewReader(sentinel+"\n"), &stdout, &stderr); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if strings.Contains(stderr.String(), sentinel) {
		t.Fatal("la contraseña apareció en stderr")
	}
	if got := stdout.String(); got != "ya existe un admin: no se crea otro\n" || users.created {
		t.Fatalf("stdout = %q, Create llamado = %v; want aviso y sin escritura", got, users.created)
	}
}

// Sin admin el seed crea el admin con la contraseña de stdin, igual que admin create --if-missing. Sin t.Parallel: usa withUsers.
func TestSeedDevAdminCreatesWhenMissing(t *testing.T) {
	users := &fakeUsers{}
	withUsers(t, users)
	var stdout, stderr bytes.Buffer
	if err := run([]string{"admin", "seed-dev"}, devEnv("dev@kaizen.test"), strings.NewReader(sentinel+"\n"), &stdout, &stderr); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if strings.Contains(stderr.String(), sentinel) {
		t.Fatal("la contraseña apareció en stderr")
	}
	if !strings.HasPrefix(stdout.String(), "admin creado: ") || !users.created {
		t.Fatalf("stdout = %q, Create llamado = %v; want admin creado", stdout.String(), users.created)
	}
}

// Bytes que no son UTF-8 fallan sin repetirse: ni el error ni la salida los muestran, ni en forma escapada.
func TestAdminCreateRejectsInvalidUTF8WithoutEcho(t *testing.T) {
	t.Parallel()
	env := func(string) (string, bool) { return "postgres://kaizen_app@127.0.0.1:1/kaizen", true }
	invalid := "\xff\xfe-secreto-\x80"
	var stdout bytes.Buffer
	err := run([]string{"admin", "create", "--email", "a@b.test", "--display-name", "Ana"}, env, strings.NewReader(invalid+"\n"), &stdout, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "UTF-8") {
		t.Fatalf("err = %v, want error de UTF-8 inválido", err)
	}
	escaped := strings.Trim(strconv.Quote(invalid), `"`)
	for _, form := range []string{invalid, escaped, `\xff`, "secreto"} {
		if strings.Contains(err.Error(), form) || strings.Contains(stdout.String(), form) {
			t.Fatalf("la entrada apareció en el error o en la salida (forma %q)", form)
		}
	}
}
