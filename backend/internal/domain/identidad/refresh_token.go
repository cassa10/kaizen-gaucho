package identidad

import (
	"strings"
	"time"
	"unicode/utf8"
)

// FamilyLifetime es el vencimiento absoluto de una familia de refresh: 30 días desde el login (ADR-0004 §9).
const FamilyLifetime = 30 * 24 * time.Hour

// RotationGrace es la ventana en la que un refresh recién revocado todavía renueva la sesión (ADR-0026).
const RotationGrace = 10 * time.Second

// maxUserAgentBytes es el tope del user agent guardado (el dominio valida el largo).
const maxUserAgentBytes = 256

// TruncateUserAgent corta el user agent a 256 bytes sin partir un carácter UTF-8.
// Antes reemplaza los bytes inválidos y quita los NUL: PostgreSQL rechaza text que no es UTF-8 válido o que trae NUL.
func TruncateUserAgent(ua string) string {
	ua = strings.ToValidUTF8(ua, "�")
	ua = strings.ReplaceAll(ua, "\x00", "")
	if len(ua) <= maxUserAgentBytes {
		return ua
	}
	cut := maxUserAgentBytes
	for cut > 0 && !utf8.RuneStart(ua[cut]) {
		cut--
	}
	return ua[:cut]
}

// RefreshToken es una fila de refresh_tokens. TokenHash es el HMAC del token; el valor en claro no se guarda.
type RefreshToken struct {
	ID           string
	UserID       string
	FamilyID     string
	TokenHash    string
	ExpiresAt    time.Time
	RevokedAt    *time.Time
	ReplacedByID *string
	UserAgent    string
}

func (t RefreshToken) Revoked() bool { return t.RevokedAt != nil }

// InGrace indica si el token se revocó hace RotationGrace o menos en el instante at. Un RevokedAt algo posterior a at también cuenta: el sello lo pone la base después de que la app lee la hora.
func (t RefreshToken) InGrace(at time.Time) bool {
	return t.RevokedAt != nil && at.Sub(*t.RevokedAt) <= RotationGrace
}

// Expired indica si el vencimiento de la familia ya llegó en el instante at.
func (t RefreshToken) Expired(at time.Time) bool { return !at.Before(t.ExpiresAt) }
