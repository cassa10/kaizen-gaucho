package identidad

import "errors"

// Errores tipados del contexto. Los handlers HTTP los mapean a RFC 9457.
var (
	ErrNotFound           = errors.New("identidad: no encontrado")
	ErrInvalidCredentials = errors.New("identidad: credenciales inválidas")
	ErrInvalidRefresh     = errors.New("identidad: refresh token inválido")
	ErrAlreadyRotated     = errors.New("identidad: refresh token ya rotado")
	ErrEmailTaken         = errors.New("identidad: email ya registrado")
	ErrAdminExists        = errors.New("identidad: ya existe un admin")
	ErrInvalidEmail       = errors.New("identidad: email inválido")
	ErrPasswordPolicy     = errors.New("identidad: contraseña fuera de política")
	ErrInvalidDisplayName = errors.New("identidad: nombre inválido")
	ErrDisplayNameTooLong = errors.New("identidad: nombre demasiado largo")
	ErrInvalidTimezone    = errors.New("identidad: zona horaria inválida")
)
