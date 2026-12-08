package main

import (
	"bytes"
	"errors"
	"io"
	"strconv"
	"strings"
	"testing"
)

// centinela es una contraseña de prueba que ningún error ni salida puede repetir.
const centinela = "hunter2-centinela-largo"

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
			if err := run(tt.args, tt.lookup, strings.NewReader(""), &bytes.Buffer{}); (err != nil) != tt.wantErr {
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
		{name: "contraseña como argumento posicional", args: []string{"admin", "create", centinela, "--email", "a@b.test", "--display-name", "Ana"}},
		{name: "contraseña en flag --password", args: []string{"admin", "create", "--email", "a@b.test", "--display-name", "Ana", "--password", centinela}},
		{name: "contraseña en flag --password=valor", args: []string{"admin", "create", "--password=" + centinela, "--email", "a@b.test", "--display-name", "Ana"}},
		{name: "contraseña después de --", args: []string{"admin", "create", "--email", "a@b.test", "--display-name", "Ana", "--", centinela}},
		{name: "flag --email sin valor", args: []string{"admin", "create", "--display-name", "Ana", "--email"}},
		{name: "falta --email", args: []string{"admin", "create", "--display-name", "Ana"}},
		{name: "falta --display-name", args: []string{"admin", "create", "--email", "a@b.test"}},
		{name: "nombre solo con espacios", args: []string{"admin", "create", "--email", "a@b.test", "--display-name", "   "}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var stdout bytes.Buffer
			err := run(tt.args, env, strings.NewReader(centinela+"\n"), &stdout)
			if err == nil {
				t.Fatal("run() debía fallar")
			}
			if strings.Contains(err.Error(), centinela) || strings.Contains(stdout.String(), centinela) {
				t.Fatalf("la contraseña apareció en el error (%q) o en la salida (%q)", err, stdout.String())
			}
		})
	}
}

func TestAdminCreateNeedsDatabaseURL(t *testing.T) {
	t.Parallel()
	noEnv := func(string) (string, bool) { return "", false }
	err := run([]string{"admin", "create", "--email", "a@b.test", "--display-name", "Ana"}, noEnv, strings.NewReader(centinela), &bytes.Buffer{})
	if err == nil || strings.Contains(err.Error(), centinela) {
		t.Fatalf("err = %v, want error de KAIZEN_DATABASE_URL", err)
	}
}

// Una contraseña fuera de política falla antes de tocar la base y sin repetirla.
func TestAdminCreatePasswordPolicyNoEcho(t *testing.T) {
	t.Parallel()
	env := func(string) (string, bool) { return "postgres://kaizen_app@127.0.0.1:1/kaizen", true }
	var stdout bytes.Buffer
	err := run([]string{"admin", "create", "--email", "a@b.test", "--display-name", "Ana"}, env, strings.NewReader("corta\n"), &stdout)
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
	err := run([]string{"admin", "create", "--email", "a@b.test", "--display-name", "Ana"}, env, strings.NewReader(centinela+"\n"), &bytes.Buffer{})
	if err == nil {
		t.Fatal("run() debía fallar sin base")
	}
	if strings.Contains(err.Error(), centinela) || strings.Contains(err.Error(), dsnSecret) {
		t.Fatalf("el error repite una contraseña: %v", err)
	}
}

// Un DSN que no se puede parsear (url.Parse incluye la URL en su error) no filtra la contraseña.
func TestAdminCreateBadDSNNoEcho(t *testing.T) {
	t.Parallel()
	env := func(string) (string, bool) {
		return "postgres://kaizen_app:" + dsnSecret + "@[::1/kaizen", true
	}
	err := run([]string{"admin", "create", "--email", "a@b.test", "--display-name", "Ana"}, env, strings.NewReader(centinela+"\n"), &bytes.Buffer{})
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

// Bytes que no son UTF-8 fallan sin repetirse: ni el error ni la salida los muestran, ni en forma escapada.
func TestAdminCreateRejectsInvalidUTF8WithoutEcho(t *testing.T) {
	t.Parallel()
	env := func(string) (string, bool) { return "postgres://kaizen_app@127.0.0.1:1/kaizen", true }
	invalid := "\xff\xfe-secreto-\x80"
	var stdout bytes.Buffer
	err := run([]string{"admin", "create", "--email", "a@b.test", "--display-name", "Ana"}, env, strings.NewReader(invalid+"\n"), &stdout)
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
