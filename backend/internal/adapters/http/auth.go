package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cassa10/kaizen-gaucho/backend/internal/domain/identidad"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/outbound"
)

const (
	refreshCookie       = "kaizen_refresh"
	refreshCookiePath   = "/api/v1/auth"
	maxBodyBytes        = 1 << 20
	maxLoginPasswordLen = 1024 // maxLength del spec (LoginRequest)
)

// AuthDeps son los puertos de identidad que usa el HTTP adapter.
type AuthDeps struct {
	Identity inbound.Identity
	Tokens   outbound.AccessTokenIssuer
	Clock    outbound.Clock
}

type authHandler struct {
	logger   *slog.Logger
	identity inbound.Identity
	limiter  *loginLimiter
}

func registerAuth(mux *http.ServeMux, logger *slog.Logger, auth AuthDeps) {
	h := &authHandler{logger: logger, identity: auth.Identity, limiter: newLoginLimiter(auth.Clock)}
	mux.Handle("POST /api/v1/auth/login", noStore(http.HandlerFunc(h.login)))
	mux.Handle("POST /api/v1/auth/refresh", noStore(http.HandlerFunc(h.refresh)))
	mux.Handle("POST /api/v1/auth/logout", noStore(http.HandlerFunc(h.logout)))
	mux.Handle("GET /api/v1/me", noStore(requireAuth(auth.Tokens, auth.Clock, http.HandlerFunc(h.me))))
	mux.Handle("PATCH /api/v1/me", noStore(requireAuth(auth.Tokens, auth.Clock, http.HandlerFunc(h.updateMe))))
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type accessTokenBody struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
}

type meBody struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	Timezone    string `json:"timezone"`
}

type updateMeRequest struct {
	Timezone string `json:"timezone"`
}

type fieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// validationProblem suma errors[] al problem (solo en 422).
type validationProblem struct {
	problem
	Errors []fieldError `json:"errors"`
}

func (h *authHandler) login(w http.ResponseWriter, r *http.Request) {
	if !requireJSON(r) {
		writeProblem(w, r, http.StatusBadRequest, "invalid-content-type", "El Content-Type debe ser application/json.")
		return
	}
	var body loginRequest
	if err := decodeJSON(w, r, &body); err != nil {
		writeBodyError(w, r, err)
		return
	}
	var errs []fieldError
	email, err := identidad.NormalizeEmail(body.Email)
	if err != nil {
		errs = append(errs, fieldError{Field: "email", Message: "Ingresá un email válido."})
	}
	switch n := utf8.RuneCountInString(body.Password); {
	case n == 0:
		errs = append(errs, fieldError{Field: "password", Message: "Ingresá la contraseña."})
	case n > maxLoginPasswordLen:
		errs = append(errs, fieldError{Field: "password", Message: "La contraseña es demasiado larga."})
	}
	if len(errs) > 0 {
		writeValidation(w, r, errs)
		return
	}

	// shortcut: la IP sale de RemoteAddr. Detrás de Cloudflare y dos Caddy es la del contenedor web hasta propagar CF-Connecting-IP (ADR-0004 riesgos, ADR-026).
	keys := []string{"email:" + email, "ip:" + clientIP(r)}
	session, wait, blocked, err := h.attemptLogin(r.Context(), keys, email, body.Password, r.UserAgent())
	if blocked {
		writeRetryAfter(w, r, wait)
		return
	}
	if errors.Is(err, identidad.ErrInvalidCredentials) {
		writeProblem(w, r, http.StatusUnauthorized, "invalid-credentials", "Email o contraseña incorrectos.")
		return
	}
	if err != nil {
		h.internalError(w, r)
		return
	}
	setRefreshCookie(w, session.RefreshToken, session.FamilyExpiresAt)
	writeJSON(w, http.StatusOK, toAccessToken(session))
}

// attemptLogin reserva un cupo en cada clave y corre el login. El cupo se cierra con defer: un panic no lo deja tomado y sigue propagándose. Solo ErrInvalidCredentials suma fallo. Si el límite ya está cerrado, devuelve blocked con la espera.
func (h *authHandler) attemptLogin(ctx context.Context, keys []string, email, password, userAgent string) (inbound.Session, time.Duration, bool, error) {
	if wait, blocked := h.limiter.reserve(keys...); blocked {
		return inbound.Session{}, wait, true, nil
	}
	failed := false
	defer func() { h.limiter.release(failed, keys...) }()
	session, err := h.identity.Login(ctx, email, password, userAgent)
	failed = errors.Is(err, identidad.ErrInvalidCredentials)
	return session, 0, false, err
}

func (h *authHandler) refresh(w http.ResponseWriter, r *http.Request) {
	if !requireJSON(r) {
		writeProblem(w, r, http.StatusBadRequest, "invalid-content-type", "El Content-Type debe ser application/json.")
		return
	}
	session, err := h.identity.Refresh(r.Context(), refreshCookieValue(r), r.UserAgent())
	if errors.Is(err, identidad.ErrInvalidRefresh) {
		clearRefreshCookie(w)
		writeProblem(w, r, http.StatusUnauthorized, "invalid-refresh", "La sesión no es válida. Volvé a entrar.")
		return
	}
	if err != nil {
		h.internalError(w, r)
		return
	}
	setRefreshCookie(w, session.RefreshToken, session.FamilyExpiresAt)
	writeJSON(w, http.StatusOK, toAccessToken(session))
}

// logout es idempotente: sin cookie responde 204 igual (ADR-0004 §12).
func (h *authHandler) logout(w http.ResponseWriter, r *http.Request) {
	if !requireJSON(r) {
		writeProblem(w, r, http.StatusBadRequest, "invalid-content-type", "El Content-Type debe ser application/json.")
		return
	}
	if raw := refreshCookieValue(r); raw != "" {
		if err := h.identity.Logout(r.Context(), raw); err != nil {
			h.internalError(w, r)
			return
		}
	}
	clearRefreshCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// Cuenta disabled: el access token sigue válido hasta su exp (máx. 15 min, ADR-0004 §12). No se consulta el status acá.
func (h *authHandler) me(w http.ResponseWriter, r *http.Request) {
	user, err := h.identity.Me(r.Context(), userIDFrom(r.Context()))
	// La cuenta borrada invalida el token: no es un 404 de recurso (RN-19 aplica a recursos ajenos).
	if errors.Is(err, identidad.ErrNotFound) {
		unauthorized(w, r)
		return
	}
	if err != nil {
		h.internalError(w, r)
		return
	}
	writeJSON(w, http.StatusOK, toMeBody(user))
}

// updateMe guarda la zona horaria (RN-34) y responde la cuenta entera, como GET /me. Una zona que no es IANA responde 422 en timezone.
func (h *authHandler) updateMe(w http.ResponseWriter, r *http.Request) {
	var body updateMeRequest
	if !readJSONBody(w, r, &body) {
		return
	}
	user, err := h.identity.UpdateTimezone(r.Context(), userIDFrom(r.Context()), body.Timezone)
	if errors.Is(err, identidad.ErrInvalidTimezone) {
		writeValidation(w, r, []fieldError{{Field: "timezone", Message: "Elegí una zona horaria IANA, por ejemplo America/Argentina/Buenos_Aires."}})
		return
	}
	if errors.Is(err, identidad.ErrNotFound) {
		unauthorized(w, r)
		return
	}
	if err != nil {
		h.internalError(w, r)
		return
	}
	writeJSON(w, http.StatusOK, toMeBody(user))
}

func toMeBody(user identidad.User) meBody {
	return meBody{ID: user.ID, Email: user.Email, DisplayName: user.DisplayName, Role: string(user.Role), Timezone: user.Timezone}
}

// internalError loguea un mensaje fijo: el error puede traer datos de la base (mismo criterio que /readyz).
func (h *authHandler) internalError(w http.ResponseWriter, r *http.Request) {
	h.logger.Error("auth request failed", "request_id", requestIDFrom(r.Context()))
	writeProblem(w, r, http.StatusInternalServerError, "internal-error", "Error interno.")
}

type userIDKey struct{}

// requireAuth valida el Bearer y deja solo el user_id en el contexto. El resto del código no vuelve a leer el header.
func requireAuth(tokens outbound.AccessTokenIssuer, clock outbound.Clock, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearerToken(r.Header.Get("Authorization"))
		if !ok {
			unauthorized(w, r)
			return
		}
		claims, err := tokens.Verify(token, clock.Now())
		if err != nil {
			unauthorized(w, r)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userIDKey{}, claims.UserID)))
	})
}

func userIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(userIDKey{}).(string)
	return id
}

// noStore evita que proxies y navegadores guarden tokens o sesiones, en éxito y en error.
func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Pragma", "no-cache")
		next.ServeHTTP(w, r)
	})
}

func bearerToken(header string) (string, bool) {
	scheme, token, found := strings.Cut(header, " ")
	if !found || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return "", false
	}
	return token, true
}

func unauthorized(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("WWW-Authenticate", "Bearer")
	writeProblem(w, r, http.StatusUnauthorized, "unauthorized", "Sesión inválida o vencida.")
}

func writeValidation(w http.ResponseWriter, r *http.Request, errs []fieldError) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(validationProblem{
		problem: newProblem(r, http.StatusUnprocessableEntity, "validation-error", "Hay campos inválidos."),
		Errors:  errs,
	})
}

// writeRetryAfter redondea hacia arriba: nunca se indica 0 segundos mientras el bloqueo sigue vigente.
func writeRetryAfter(w http.ResponseWriter, r *http.Request, wait time.Duration) {
	secs := int((wait + time.Second - 1) / time.Second)
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	writeProblem(w, r, http.StatusTooManyRequests, "rate-limited", "Demasiados intentos. Esperá antes de volver a intentar.")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func toAccessToken(s inbound.Session) accessTokenBody {
	return accessTokenBody{AccessToken: s.AccessToken, TokenType: "Bearer", ExpiresIn: int(s.ExpiresIn / time.Second)}
}

// requireJSON acepta application/json con parámetros (charset). Es la defensa CSRF de ADR-0004 §11.
func requireJSON(r *http.Request) bool {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mt == "application/json"
}

func refreshCookieValue(r *http.Request) string {
	c, err := r.Cookie(refreshCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

// setRefreshCookie: HttpOnly, Secure siempre (también en local, ADR-0004 §10), SameSite=Strict.
func setRefreshCookie(w http.ResponseWriter, raw string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookie,
		Value:    raw,
		Path:     refreshCookiePath,
		Expires:  expires,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	})
}

// clearRefreshCookie usa Max-Age=0 con los mismos atributos (ADR-0004 §10).
func clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookie,
		Path:     refreshCookiePath,
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	})
}

// clientIP toma solo RemoteAddr: nunca X-Forwarded-For, que cualquiera puede mandar.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
