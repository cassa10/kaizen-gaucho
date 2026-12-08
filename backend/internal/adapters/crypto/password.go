// Package crypto implementa los puertos criptográficos de identidad: Argon2id, JWT HS256, HMAC y tokens opacos (ADR-0004).
package crypto

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Parámetros mínimos de OWASP y RFC 9106 §3.1 (ADR-0004 §1).
const (
	argonTime    = 2
	argonMemory  = 19456 // KiB
	argonThreads = 1
	argonKeyLen  = 32
	argonSaltLen = 16
)

// Topes de lo que viene de un hash guardado (ADR-0004 §1): un hash corrupto no puede pedir memoria ni CPU sin límite.
const (
	maxArgonMemory  = 262144 // KiB (256 MiB)
	maxArgonTime    = 10
	maxArgonThreads = 8
	maxArgonSalt    = 64
)

// Cada Argon2id reserva 19 MiB: sin tope, un login masivo agota la memoria del proceso.
const maxArgonConcurrent = 4

var argonSlots = make(chan struct{}, maxArgonConcurrent)

// deriveArgon2id es el cómputo de Argon2id. Es variable para que el test cuente las llamadas concurrentes.
var deriveArgon2id = argon2.IDKey

var (
	errMalformedHash   = errors.New("hash de contraseña malformado")
	errHashOutOfBounds = errors.New("hash de contraseña con parámetros fuera de límite")
)

// PasswordHasher usa Argon2id en formato PHC. Verify toma los parámetros del propio hash.
type PasswordHasher struct{}

func (PasswordHasher) Hash(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("sal: %w", err)
	}
	key := argonKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

func (PasswordHasher) Verify(password, encoded string) (bool, error) {
	h, err := parseHash(encoded)
	if err != nil {
		return false, err
	}
	got := argonKey([]byte(password), h.salt, h.passes, h.memory, h.threads, argonKeyLen)
	return subtle.ConstantTimeCompare(got, h.key) == 1, nil
}

// argonKey calcula Argon2id con un cupo del semáforo: a lo sumo maxArgonConcurrent a la vez.
func argonKey(password, salt []byte, passes, memory uint32, threads uint8, keyLen uint32) []byte {
	argonSlots <- struct{}{}
	defer func() { <-argonSlots }()
	return deriveArgon2id(password, salt, passes, memory, threads, keyLen)
}

// argonHash son los datos de un hash PHC ya validados.
type argonHash struct {
	passes  uint32
	memory  uint32
	threads uint8
	salt    []byte
	key     []byte
}

// parseHash valida el formato y los topes antes de calcular nada: un hash hostil no llega a Argon2.
func parseHash(encoded string) (argonHash, error) {
	// Formato: "", "argon2id", "v=19", "m=..,t=..,p=..", sal, hash.
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return argonHash{}, errMalformedHash
	}
	m, t, p, err := parseParams(parts[3])
	if err != nil {
		return argonHash{}, err
	}
	if m > maxArgonMemory || t < 1 || t > maxArgonTime || p < 1 || p > maxArgonThreads {
		return argonHash{}, errHashOutOfBounds
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return argonHash{}, errMalformedHash
	}
	key, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return argonHash{}, errMalformedHash
	}
	if len(salt) < argonSaltLen || len(salt) > maxArgonSalt || len(key) != argonKeyLen {
		return argonHash{}, errHashOutOfBounds
	}
	return argonHash{passes: uint32(t), memory: uint32(m), threads: uint8(p), salt: salt, key: key}, nil
}

// parseParams lee "m=..,t=..,p=.." en ese orden y rechaza cualquier texto de más (p. ej. "p=1xyz").
func parseParams(s string) (m, t, p uint64, err error) {
	fields := strings.Split(s, ",")
	if len(fields) != 3 {
		return 0, 0, 0, errMalformedHash
	}
	var vals [3]uint64
	for i, prefix := range []string{"m=", "t=", "p="} {
		num, ok := strings.CutPrefix(fields[i], prefix)
		if !ok {
			return 0, 0, 0, errMalformedHash
		}
		vals[i], err = strconv.ParseUint(num, 10, 64)
		if err != nil {
			return 0, 0, 0, errMalformedHash
		}
	}
	return vals[0], vals[1], vals[2], nil
}
