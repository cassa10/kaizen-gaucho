// Package http expone los handlers REST y de salud. Valida el input en el borde.
package http

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/cassa10/kaizen-gaucho/backend/internal/app/habit"
	"github.com/cassa10/kaizen-gaucho/backend/internal/app/monthlyreview"
	"github.com/cassa10/kaizen-gaucho/backend/internal/ports/inbound"
)

// readyTimeout limita el ping y la verificación de esquema de /readyz.
const readyTimeout = 2 * time.Second

// ReadyChecker lo satisface postgres.Readiness. Lo define el consumidor, para no importar pgx acá.
type ReadyChecker interface {
	Ready(ctx context.Context) error
}

type healthBody struct {
	Status  string `json:"status"`
	Version string `json:"version"`
}

// RouterDeps junta lo que necesita NewRouter. Los campos van por nombre: una feature nueva suma un campo sin tocar las llamadas que no lo usan.
type RouterDeps struct {
	Logger         *slog.Logger
	Ready          ReadyChecker
	Creations      Creations
	Version        string
	Auth           AuthDeps
	Inbox          inbound.Inbox
	Kanban         inbound.Kanban
	DailyPlans     inbound.DailyPlans
	Settings       inbound.Settings
	Areas          inbound.Areas
	Resources      inbound.Resources
	Readings       inbound.Readings
	Goals          inbound.Goals
	Habits         *habit.Service
	Visions        inbound.AnnualVisions
	WeeklyReviews  inbound.WeeklyReviews
	MonthlyReviews *monthlyreview.Service
}

func NewRouter(d RouterDeps) http.Handler {
	return newRouter(d)
}

func newRouter(d RouterDeps) chi.Router {
	logger, ready, version, auth := d.Logger, d.Ready, d.Version, d.Auth
	mux := chi.NewRouter()
	mux.Use(requestID, canonicalRoutePath, middleware.GetHead)
	mux.Get("/api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(healthBody{Status: "ok", Version: version})
	})
	mux.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel()
		if err := ready.Ready(ctx); err != nil {
			// Mensaje fijo: el error puede traer la URL o datos de la base, no se loguea.
			logger.Warn("readiness check failed", "request_id", requestIDFrom(r.Context()))
			writeProblem(w, r, http.StatusServiceUnavailable, "service-unavailable", "La base de datos no está lista.")
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	h := &authHandler{logger: logger, identity: auth.Identity, limiter: newLoginLimiter(auth.Clock)}
	mux.Group(func(r chi.Router) {
		r.Use(noStore)
		r.Post("/api/v1/auth/login", h.login)
		r.Post("/api/v1/auth/refresh", h.refresh)
		r.Post("/api/v1/auth/logout", h.logout)
	})
	mux.Group(func(r chi.Router) {
		r.Use(noStore, func(next http.Handler) http.Handler {
			return requireAuth(auth.Tokens, auth.Clock, next)
		})
		r.Get("/api/v1/me", h.me)
		r.Patch("/api/v1/me", h.updateMe)
		// Datos del Usuario: exigen JWT y no se guardan en caché.
		registerInbox(r, logger, d.Inbox, d.Creations)
		registerKanban(r, logger, d.Kanban, d.Creations)
		registerDailyPlans(r, logger, d.DailyPlans)
		registerSettings(r, logger, d.Settings)
		registerVisions(r, logger, d.Visions)
		registerAreas(r, logger, d.Areas, d.Creations)
		registerResources(r, logger, d.Resources, d.Creations)
		registerReadings(r, logger, d.Readings, d.Creations)
		registerGoals(r, logger, d.Goals, d.Creations)
		registerHabits(r, logger, d.Habits, d.Creations)
		registerWeeklyReviews(r, logger, d.WeeklyReviews)
		registerMonthlyReviews(r, logger, d.MonthlyReviews)
	})
	mux.NotFound(unmatchedRoute)
	mux.MethodNotAllowed(unmatchedRoute)
	return mux
}

func unmatchedRoute(w http.ResponseWriter, r *http.Request) {
	rctx := chi.RouteContext(r.Context())
	if strings.HasPrefix(rctx.RoutePath, "/api/") {
		writeProblem(w, r, http.StatusNotFound, "not-found", "La ruta no existe.")
		return
	}
	// Fuera de /api/ las únicas rutas son las sondas GET, que también aceptan HEAD.
	if rctx.Routes.Match(chi.NewRouteContext(), http.MethodGet, rctx.RoutePath) {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	http.NotFound(w, r)
}

// Conserva las redirecciones de ServeMux y mantiene las barras escapadas dentro de su segmento.
func canonicalRoutePath(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		escaped := r.URL.EscapedPath()
		clean := escaped
		if r.Method != http.MethodConnect {
			clean = path.Clean("/" + strings.TrimPrefix(escaped, "/"))
			if clean != "/" && strings.HasSuffix(escaped, "/") {
				clean += "/"
			}
		}
		if clean == "/api" {
			clean += "/"
		}
		if clean != escaped {
			target := clean
			if r.URL.RawQuery != "" {
				target += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, target, http.StatusTemporaryRedirect)
			return
		}
		if r.URL.RawPath != "" {
			segments := strings.Split(escaped, "/")
			for i, segment := range segments {
				decoded, _ := url.PathUnescape(segment)
				segments[i] = url.PathEscape(decoded)
			}
			escaped = strings.Join(segments, "/")
		}
		chi.RouteContext(r.Context()).RoutePath = escaped
		next.ServeHTTP(w, r)
	})
}

func routeParam(r *http.Request, name string) string {
	value, _ := url.PathUnescape(chi.URLParam(r, name))
	return value
}
