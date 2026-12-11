// Package http expone los handlers REST y de salud. Valida el input en el borde.
package http

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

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

func NewRouter(logger *slog.Logger, ready ReadyChecker, version string, auth AuthDeps, inboxSvc inbound.Inbox, kanbanSvc inbound.Kanban, dailyPlanSvc inbound.DailyPlans, settingsSvc inbound.Settings) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(healthBody{Status: "ok", Version: version})
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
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
	registerAuth(mux, logger, auth)
	registerInbox(mux, logger, auth, inboxSvc, kanbanSvc, dailyPlanSvc, settingsSvc)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeProblem(w, r, http.StatusNotFound, "not-found", "La ruta no existe.")
	})
	return requestID(mux)
}
