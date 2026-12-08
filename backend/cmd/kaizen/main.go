// Command kaizen es el CLI de tareas puntuales: `migrate up` y `admin create` (ADR-0004 §16).
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/cassa10/kaizen-gaucho/backend/internal/adapters/crypto"
	"github.com/cassa10/kaizen-gaucho/backend/internal/adapters/postgres"
	"github.com/cassa10/kaizen-gaucho/backend/internal/app/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/ids"
)

const usage = "usage: kaizen migrate up | kaizen admin create --email <email> --display-name <nombre>"

func main() {
	if err := run(os.Args[1:], os.LookupEnv, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "kaizen:", err)
		os.Exit(1)
	}
}

func run(args []string, lookup func(key string) (string, bool), stdin io.Reader, stdout io.Writer) error {
	if len(args) >= 2 && args[0] == "admin" && args[1] == "create" {
		return adminCreate(args[2:], lookup, stdin, stdout)
	}
	switch strings.Join(args, " ") {
	case "migrate up":
		url, ok := lookup("KAIZEN_MIGRATE_DATABASE_URL")
		if !ok || url == "" {
			return errors.New("KAIZEN_MIGRATE_DATABASE_URL is required")
		}
		return postgres.MigrateUp(context.Background(), url)
	default:
		return errors.New(usage)
	}
}

// adminCreate lee la contraseña de stdin. Ningún error ni la salida repite el valor de un argumento: los errores de flags no se imprimen.
func adminCreate(args []string, lookup func(key string) (string, bool), stdin io.Reader, stdout io.Writer) error {
	fs := flag.NewFlagSet("admin create", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // flag imprime el texto de los flags desconocidos, incluido el valor de --password
	email := fs.String("email", "", "")
	displayName := fs.String("display-name", "", "")
	if err := fs.Parse(args); err != nil {
		return errors.New("admin create: flags inválidos; la contraseña va por stdin, nunca por flag")
	}
	if fs.NArg() > 0 {
		return errors.New("admin create: no acepta argumentos posicionales; la contraseña va por stdin")
	}
	if *email == "" || *displayName == "" {
		return errors.New("admin create: --email y --display-name son obligatorios")
	}
	url, ok := lookup("KAIZEN_DATABASE_URL")
	if !ok || url == "" {
		return errors.New("KAIZEN_DATABASE_URL is required")
	}
	password, err := readPassword(stdin)
	if err != nil {
		return err
	}

	ctx := context.Background()
	pool, err := postgres.NewPool(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	admin := identidad.NewAdmin(postgres.NewUserRepository(pool), crypto.PasswordHasher{}, ids.Generator{})
	id, err := admin.CreateAdmin(ctx, *email, *displayName, password)
	if err != nil {
		return fmt.Errorf("admin create: %w", err)
	}
	_, err = fmt.Fprintf(stdout, "admin creado: %s\n", id)
	return err
}

// maxPasswordInput acota la línea de stdin: la contraseña máxima (128 puntos de código) cabe de sobra.
const maxPasswordInput = 1024

// readPassword toma la primera línea de stdin sin el fin de línea (\n o \r\n). Si la línea no termina dentro del límite, falla sin repetir lo leído. Rechaza lo que no es UTF-8 válido sin mostrarlo (ADR-0004 §16).
func readPassword(stdin io.Reader) (string, error) {
	line, err := bufio.NewReader(io.LimitReader(stdin, maxPasswordInput)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", errors.New("no se pudo leer la contraseña de stdin")
	}
	if len(line) >= maxPasswordInput && !strings.HasSuffix(line, "\n") {
		return "", errors.New("la contraseña de stdin supera el límite o no tiene fin de línea")
	}
	password := strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if !utf8.ValidString(password) {
		return "", errors.New("la contraseña de stdin no es UTF-8 válido")
	}
	return password, nil
}
