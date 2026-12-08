package crypto

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/argon2"
)

func TestHashFormatIsPHCWithOWASPParams(t *testing.T) {
	t.Parallel()
	h, err := PasswordHasher{}.Hash("contraseña-de-prueba")
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	parts := strings.Split(h, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v=19" || parts[3] != "m=19456,t=2,p=1" {
		t.Fatalf("hash = %q, want $argon2id$v=19$m=19456,t=2,p=1$<sal>$<hash>", h)
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) != 16 {
		t.Fatalf("sal: len %d, err %v; want 16 bytes en base64 sin padding", len(salt), err)
	}
	key, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(key) != 32 {
		t.Fatalf("hash: len %d, err %v; want 32 bytes", len(key), err)
	}
}

func TestHashUsesFreshSalt(t *testing.T) {
	t.Parallel()
	a, _ := PasswordHasher{}.Hash("misma-contraseña")
	b, _ := PasswordHasher{}.Hash("misma-contraseña")
	if a == b {
		t.Fatal("dos hashes de la misma contraseña no deben ser iguales (sal aleatoria)")
	}
}

func TestVerify(t *testing.T) {
	t.Parallel()
	const pw = "contraseña-de-prueba"
	h, err := PasswordHasher{}.Hash(pw)
	if err != nil {
		t.Fatalf("Hash: %v", err)
	}
	tests := []struct {
		name     string
		password string
		want     bool
	}{
		{name: "contraseña correcta", password: pw, want: true},
		{name: "contraseña incorrecta", password: pw + "x", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := PasswordHasher{}.Verify(tt.password, h)
			if err != nil {
				t.Fatalf("Verify: %v", err)
			}
			if got != tt.want {
				t.Fatalf("Verify = %v, want %v", got, tt.want)
			}
		})
	}
}

// Un hash con otros parámetros se verifica con los que trae guardados (ADR-0004 §1: subir parámetros no invalida hashes viejos).
func TestVerifyUsesStoredParams(t *testing.T) {
	t.Parallel()
	salt := []byte("sal-de-16-bytes!")
	key := argon2.IDKey([]byte("pw-de-prueba-larga"), salt, 1, 64, 1, 32)
	encoded := fmt.Sprintf("$argon2id$v=19$m=64,t=1,p=1$%s$%s",
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))

	got, err := PasswordHasher{}.Verify("pw-de-prueba-larga", encoded)
	if err != nil || !got {
		t.Fatalf("Verify con parámetros guardados = %v, %v; want true, nil", got, err)
	}
}

func TestVerifyMalformedHashIsError(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		encoded string
	}{
		{name: "vacío", encoded: ""},
		{name: "otro algoritmo", encoded: "$bcrypt$abc"},
		{name: "versión distinta", encoded: "$argon2id$v=18$m=19456,t=2,p=1$c2FsAAAAAAAAAAAAAAAAAA$AAAA"},
		{name: "parámetros ilegibles", encoded: "$argon2id$v=19$m=x,t=2,p=1$c2FsAAAAAAAAAAAAAAAAAA$AAAA"},
		{name: "tiempo cero", encoded: "$argon2id$v=19$m=19456,t=0,p=1$c2FsAAAAAAAAAAAAAAAAAA$AAAA"},
		{name: "paralelismo cero", encoded: "$argon2id$v=19$m=19456,t=2,p=0$c2FsAAAAAAAAAAAAAAAAAA$AAAA"},
		{name: "sal no base64", encoded: "$argon2id$v=19$m=19456,t=2,p=1$%%%$AAAA"},
		{name: "hash vacío", encoded: "$argon2id$v=19$m=19456,t=2,p=1$c2FsAAAAAAAAAAAAAAAAAA$"},
		{name: "texto de más en p", encoded: "$argon2id$v=19$m=19456,t=2,p=1xyz$c2FsAAAAAAAAAAAAAAAAAA$AAAA"},
		{name: "memoria de 4 GiB no se calcula", encoded: "$argon2id$v=19$m=4294967295,t=2,p=1$c2FsAAAAAAAAAAAAAAAAAA$AAAA"},
		{name: "hash de 3 bytes", encoded: "$argon2id$v=19$m=19456,t=2,p=1$c2FsAAAAAAAAAAAAAAAAAA$AAAA"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := (PasswordHasher{}).Verify("x", tt.encoded); err == nil {
				t.Fatal("Verify debía fallar con hash malformado")
			}
		})
	}
}

// encodeHash arma un PHC con los parámetros, la sal y la clave dados, en base64 sin padding.
func encodeHash(params string, salt, key []byte) string {
	return fmt.Sprintf("$argon2id$v=19$%s$%s$%s",
		params, base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key))
}

// Cada tope de ADR-0004 §1 se prueba en el borde: lo que está en el tope pasa y lo que lo pasa se rechaza.
func TestParseHashBounds(t *testing.T) {
	t.Parallel()
	salt16, key32 := make([]byte, 16), make([]byte, 32)
	tests := []struct {
		name    string
		encoded string
		wantErr error
	}{
		{name: "parámetros de OWASP", encoded: encodeHash("m=19456,t=2,p=1", salt16, key32)},
		{name: "memoria en el tope (256 MiB)", encoded: encodeHash("m=262144,t=2,p=1", salt16, key32)},
		{name: "memoria por encima del tope", encoded: encodeHash("m=262145,t=2,p=1", salt16, key32), wantErr: errHashOutOfBounds},
		{name: "tiempo en el tope", encoded: encodeHash("m=19456,t=10,p=1", salt16, key32)},
		{name: "tiempo por encima del tope", encoded: encodeHash("m=19456,t=11,p=1", salt16, key32), wantErr: errHashOutOfBounds},
		{name: "tiempo cero", encoded: encodeHash("m=19456,t=0,p=1", salt16, key32), wantErr: errHashOutOfBounds},
		{name: "paralelismo en el tope", encoded: encodeHash("m=19456,t=2,p=8", salt16, key32)},
		{name: "paralelismo por encima del tope", encoded: encodeHash("m=19456,t=2,p=9", salt16, key32), wantErr: errHashOutOfBounds},
		{name: "paralelismo cero", encoded: encodeHash("m=19456,t=2,p=0", salt16, key32), wantErr: errHashOutOfBounds},
		{name: "sal de 15 bytes", encoded: encodeHash("m=19456,t=2,p=1", make([]byte, 15), key32), wantErr: errHashOutOfBounds},
		{name: "sal de 16 bytes", encoded: encodeHash("m=19456,t=2,p=1", salt16, key32)},
		{name: "sal de 64 bytes", encoded: encodeHash("m=19456,t=2,p=1", make([]byte, 64), key32)},
		{name: "sal de 65 bytes", encoded: encodeHash("m=19456,t=2,p=1", make([]byte, 65), key32), wantErr: errHashOutOfBounds},
		{name: "clave de 31 bytes", encoded: encodeHash("m=19456,t=2,p=1", salt16, make([]byte, 31)), wantErr: errHashOutOfBounds},
		{name: "clave de 33 bytes", encoded: encodeHash("m=19456,t=2,p=1", salt16, make([]byte, 33)), wantErr: errHashOutOfBounds},
		{name: "p con texto de más", encoded: encodeHash("m=19456,t=2,p=1xyz", salt16, key32), wantErr: errMalformedHash},
		{name: "falta p", encoded: encodeHash("m=19456,t=2", salt16, key32), wantErr: errMalformedHash},
		{name: "parámetro de más", encoded: encodeHash("m=19456,t=2,p=1,x=1", salt16, key32), wantErr: errMalformedHash},
		{name: "signo en m", encoded: encodeHash("m=+19456,t=2,p=1", salt16, key32), wantErr: errMalformedHash},
		{name: "parámetros en otro orden", encoded: encodeHash("t=2,m=19456,p=1", salt16, key32), wantErr: errMalformedHash},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := parseHash(tt.encoded)
			if tt.wantErr == nil && err != nil {
				t.Fatalf("parseHash() err = %v, want nil", err)
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Fatalf("parseHash() err = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

// Con el semáforo, a lo sumo maxArgonConcurrent Argon2id corren a la vez. El cómputo se reemplaza por un hook que se bloquea hasta que el test lo suelta.
// Cambia deriveArgon2id, una variable global: queda serial (sin t.Parallel).
func TestArgonConcurrencyIsBounded(t *testing.T) {
	orig := deriveArgon2id
	t.Cleanup(func() { deriveArgon2id = orig })
	started := make(chan struct{}, 16)
	release := make(chan struct{})
	deriveArgon2id = func(_, _ []byte, _ uint32, _ uint32, _ uint8, keyLen uint32) []byte {
		started <- struct{}{}
		<-release
		return make([]byte, keyLen)
	}

	var wg sync.WaitGroup
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	// Si el test falla antes de soltar el hook, los cómputos quedarían con los cupos globales tomados y colgarían al resto del paquete.
	t.Cleanup(func() {
		unblock()
		wg.Wait()
	})
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = PasswordHasher{}.Hash("contraseña-de-prueba")
		}()
	}
	for range maxArgonConcurrent {
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatal("no entraron las Argon2id permitidas")
		}
	}
	// Con los cupos tomados no entra una quinta. Se mira el estado del semáforo y no el reloj: los cupos están todos tomados, no hay uno libre y no arrancó otro cómputo.
	if n := len(argonSlots); n != maxArgonConcurrent {
		t.Fatalf("cupos tomados = %d, want %d", n, maxArgonConcurrent)
	}
	select {
	case argonSlots <- struct{}{}:
		<-argonSlots // el sondeo devuelve el cupo que tomó
		t.Fatalf("quedó un cupo libre: entraría una Argon2id más de las %d permitidas a la vez", maxArgonConcurrent)
	default:
	}
	select {
	case <-started:
		t.Fatalf("entró una Argon2id más de las %d permitidas a la vez", maxArgonConcurrent)
	default:
	}
	unblock()
	wg.Wait()
}

// Un panic dentro del cómputo no deja el cupo tomado: con tantos panics como cupos, el hash siguiente sigue corriendo y no se cuelga.
// Cambia deriveArgon2id y argonSlots, variables globales: queda serial (sin t.Parallel).
func TestArgonPanicReleasesSlot(t *testing.T) {
	origDerive, origSlots := deriveArgon2id, argonSlots
	t.Cleanup(func() { deriveArgon2id, argonSlots = origDerive, origSlots })
	// Semáforo propio: si un cupo se filtra, no cuelga a los demás tests del paquete.
	argonSlots = make(chan struct{}, maxArgonConcurrent)
	deriveArgon2id = func(_, _ []byte, _ uint32, _ uint32, _ uint8, _ uint32) []byte { panic("argon roto") }

	for i := range maxArgonConcurrent {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("hash %d no llegó al cómputo con panic", i+1)
				}
			}()
			_, _ = PasswordHasher{}.Hash("contraseña-de-prueba")
		}()
	}

	deriveArgon2id = func(_, _ []byte, _ uint32, _ uint32, _ uint8, keyLen uint32) []byte { return make([]byte, keyLen) }
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = PasswordHasher{}.Hash("contraseña-de-prueba")
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("el hash quedó esperando un cupo: el panic dejó el semáforo tomado")
	}
}
