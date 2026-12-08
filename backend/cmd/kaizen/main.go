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
	domain "github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/platform/ids"
)

const usage = "usage: kaizen migrate up | kaizen admin create --email <email> --display-name <nombre> [--if-missing] | kaizen admin seed-dev"

// devAdminDisplayName es el nombre del admin de dev que crea el servicio seed del compose.
const devAdminDisplayName = "Admin local"

func main() {
	if err := run(os.Args[1:], os.LookupEnv, os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "kaizen:", err)
		os.Exit(1)
	}
}

func run(args []string, lookup func(key string) (string, bool), stdin io.Reader, stdout, stderr io.Writer) error {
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
	case "admin seed-dev":
		return seedDevAdmin(lookup, stdin, stdout, stderr)
	default:
		return errors.New(usage)
	}
}

// openAdmin arma el caso de uso sobre PostgreSQL. Los tests lo reemplazan para no necesitar una base.
var openAdmin = func(ctx context.Context, url string) (*identidad.Admin, func(), error) {
	pool, err := postgres.NewPool(ctx, url)
	if err != nil {
		return nil, nil, err
	}
	return identidad.NewAdmin(postgres.NewUserRepository(pool), crypto.PasswordHasher{}, ids.Generator{}), pool.Close, nil
}

// adminCreate lee la contraseña de stdin. Ningún error ni la salida repite el valor de un argumento: los errores de flags no se imprimen.
func adminCreate(args []string, lookup func(key string) (string, bool), stdin io.Reader, stdout io.Writer) error {
	fs := flag.NewFlagSet("admin create", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // flag imprime el texto de los flags desconocidos, incluido el valor de --password
	email := fs.String("email", "", "")
	displayName := fs.String("display-name", "", "")
	ifMissing := fs.Bool("if-missing", false, "")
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
	return createAdmin(url, *email, *displayName, password, *ifMissing, stdout)
}

// createAdmin da de alta el admin en la base de url. Con ifMissing, si ya hay un admin sale sin error y sin escribir.
func createAdmin(url, email, displayName, password string, ifMissing bool, stdout io.Writer) error {
	ctx := context.Background()
	admin, closeDB, err := openAdmin(ctx, url)
	if err != nil {
		return err
	}
	defer closeDB()
	id, err := admin.CreateAdmin(ctx, email, displayName, password)
	if ifMissing && errors.Is(err, domain.ErrAdminExists) {
		_, err = fmt.Fprintln(stdout, "ya existe un admin: no se crea otro")
		return err
	}
	if err != nil {
		return fmt.Errorf("admin create: %w", err)
	}
	_, err = fmt.Fprintf(stdout, "admin creado: %s\n", id)
	return err
}

// seedDevAdmin crea el admin de dev del compose. Sin KAIZEN_DEV_ADMIN_EMAIL avisa por stderr y sale sin error sin abrir la base. La contraseña va por stdin; con email y sin ella falla.
func seedDevAdmin(lookup func(key string) (string, bool), stdin io.Reader, stdout, stderr io.Writer) error {
	email, ok := lookup("KAIZEN_DEV_ADMIN_EMAIL")
	if !ok || email == "" {
		_, err := fmt.Fprintln(stderr, "sin admin dev: definí KAIZEN_DEV_ADMIN_EMAIL y KAIZEN_DEV_ADMIN_PASSWORD en deploy/.env")
		return err
	}
	password, err := readPassword(stdin)
	if err != nil {
		return err
	}
	if password == "" {
		return errors.New("sin admin dev: falta la contraseña por stdin (KAIZEN_DEV_ADMIN_PASSWORD en deploy/.env)")
	}
	url, ok := lookup("KAIZEN_DATABASE_URL")
	if !ok || url == "" {
		return errors.New("KAIZEN_DATABASE_URL is required")
	}
	return createAdmin(url, email, devAdminDisplayName, password, true, stdout)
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
