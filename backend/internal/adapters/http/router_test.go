package http

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeReady struct {
	err error
}

func (f fakeReady) Ready(context.Context) error { return f.err }

type readyFunc func(ctx context.Context) error

func (f readyFunc) Ready(ctx context.Context) error { return f(ctx) }

func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func serve(h http.Handler, method, path string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestRoutingCompatibility(t *testing.T) {
	t.Parallel()
	h := NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{})
	for _, tt := range []struct {
		method, path                        string
		status                              int
		allow, location, cache, contentType string
	}{
		{"HEAD", "/api/v1/health", 200, "", "", "", "application/json"},
		{"HEAD", "/api/v1/me", 401, "", "", "no-store", "application/problem+json"},
		{"OPTIONS", "/api/v1/me", 404, "", "", "", "application/problem+json"},
		{"PROPFIND", "/api/v1/health", 404, "", "", "", "application/problem+json"},
		{"GET", "/api/v1/me/", 404, "", "", "", "application/problem+json"},
		{"GET", "/api/v1/daily-plans/", 404, "", "", "", "application/problem+json"},
		{"POST", "/healthz", 405, "GET, HEAD", "", "", "text/plain; charset=utf-8"},
		{"POST", "/missing", 404, "", "", "", "text/plain; charset=utf-8"},
		{"GET", "/api?q=1", 307, "", "/api/?q=1", "", "text/html; charset=utf-8"},
		{"GET", "/api//v1/health?q=1", 307, "", "/api/v1/health?q=1", "", "text/html; charset=utf-8"},
		{"GET", "/api/v1/%68ealth", 200, "", "", "", "application/json"},
	} {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			rec := serve(h, tt.method, tt.path, map[string]string{headerRequestID: "req-42"})
			if rec.Code != tt.status ||
				rec.Header().Get("Allow") != tt.allow ||
				rec.Header().Get("Location") != tt.location ||
				rec.Header().Get("Cache-Control") != tt.cache ||
				rec.Header().Get("Content-Type") != tt.contentType ||
				rec.Header().Get(headerRequestID) != "req-42" {
				t.Fatalf("status=%d headers=%v body=%s", rec.Code, rec.Header(), rec.Body)
			}
		})
	}
}

func TestRoutes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		method      string
		path        string
		ready       ReadyChecker
		wantStatus  int
		wantContent string
		wantEmpty   bool // el 200 no lleva body: ni un problem ni un JSON de más
	}{
		{name: "health", method: http.MethodGet, path: "/api/v1/health", ready: fakeReady{}, wantStatus: http.StatusOK, wantContent: "application/json"},
		{name: "liveness", method: http.MethodGet, path: "/healthz", ready: fakeReady{}, wantStatus: http.StatusOK, wantEmpty: true},
		{name: "readyz ok", method: http.MethodGet, path: "/readyz", ready: fakeReady{}, wantStatus: http.StatusOK, wantEmpty: true},
		{
			name:        "readyz no listo",
			method:      http.MethodGet,
			path:        "/readyz",
			ready:       fakeReady{err: errors.New("connection refused")},
			wantStatus:  http.StatusServiceUnavailable,
			wantContent: "application/problem+json",
		},
		{name: "ruta /api inexistente", method: http.MethodGet, path: "/api/v1/nope", ready: fakeReady{}, wantStatus: http.StatusNotFound, wantContent: "application/problem+json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := serve(NewRouter(discardLogger(), tt.ready, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{}), tt.method, tt.path, nil)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantContent != "" && rec.Header().Get("Content-Type") != tt.wantContent {
				t.Fatalf("Content-Type = %q, want %q", rec.Header().Get("Content-Type"), tt.wantContent)
			}
			if tt.wantEmpty && rec.Body.Len() != 0 {
				t.Fatalf("body = %q, want vacío", rec.Body.String())
			}
		})
	}
}

func TestHealthBody(t *testing.T) {
	t.Parallel()
	rec := serve(NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{}), http.MethodGet, "/api/v1/health", nil)
	var got healthBody
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("body no es JSON: %v", err)
	}
	if want := (healthBody{Status: "ok", Version: "dev"}); got != want {
		t.Fatalf("body = %+v, want %+v", got, want)
	}
}

func TestProblemBody(t *testing.T) {
	t.Parallel()
	rec := serve(NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{}), http.MethodGet, "/api/v1/nope", map[string]string{headerRequestID: "req-42"})
	var got problem
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("body no es JSON: %v", err)
	}
	want := problem{
		Type:      "https://kaicho.jocasforge.com.ar/problems/not-found",
		Title:     "Not Found",
		Status:    http.StatusNotFound,
		Detail:    "La ruta no existe.",
		Instance:  "/api/v1/nope",
		Code:      "not-found",
		RequestID: "req-42",
	}
	if got != want {
		t.Fatalf("problem = %+v, want %+v", got, want)
	}
}

func TestRequestID(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		incoming string
		wantSame bool
	}{
		{name: "token sano se reutiliza", incoming: "abc-123", wantSame: true},
		{name: "64 caracteres se reutilizan", incoming: strings.Repeat("a", 64), wantSame: true},
		{name: "65 caracteres se regeneran", incoming: strings.Repeat("a", 65)},
		{name: "caracteres inválidos se regeneran", incoming: "bad id!"},
		{name: "sin header se genera", incoming: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			hdr := map[string]string{}
			if tt.incoming != "" {
				hdr[headerRequestID] = tt.incoming
			}
			got := serve(NewRouter(discardLogger(), fakeReady{}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{}), http.MethodGet, "/healthz", hdr).Header().Get(headerRequestID)
			if tt.wantSame {
				if got != tt.incoming {
					t.Fatalf("X-Request-ID = %q, want %q", got, tt.incoming)
				}
				return
			}
			if len(got) != 36 || got == tt.incoming {
				t.Fatalf("X-Request-ID = %q, want UUID generado", got)
			}
		})
	}
}

// El readyz de /readyz tiene que loguear un mensaje fijo, con request_id y sin el error crudo.
func TestReadyzLogsFixedMessage(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	const secret = "postgres://kaizen_app:s3cret@db/kaizen"
	h := NewRouter(logger, fakeReady{err: errors.New(secret)}, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{})

	rec := serve(h, http.MethodGet, "/readyz", map[string]string{headerRequestID: "req-7"})
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	logs := buf.String()
	if !strings.Contains(logs, `"msg":"readiness check failed"`) || !strings.Contains(logs, `"request_id":"req-7"`) {
		t.Fatalf("log sin mensaje fijo o request_id: %s", logs)
	}
	if strings.Contains(logs, "s3cret") || strings.Contains(logs, "postgres://") {
		t.Fatalf("log con datos de conexión: %s", logs)
	}
	if strings.Contains(rec.Body.String(), "s3cret") {
		t.Fatalf("problem con datos de conexión: %s", rec.Body.String())
	}
}

// Verifica el límite de 2 s de /readyz sin dormir: mira el deadline del contexto que recibe el chequeo.
func TestReadyzDeadline(t *testing.T) {
	t.Parallel()
	var remaining time.Duration
	var hasDeadline bool
	ready := readyFunc(func(ctx context.Context) error {
		var d time.Time
		d, hasDeadline = ctx.Deadline()
		remaining = time.Until(d)
		return nil
	})
	serve(NewRouter(discardLogger(), ready, "dev", testAuthDeps(&fakeIdentity{}), &fakeInbox{}, &fakeKanban{}, &fakeDailyPlans{}, &fakeSettings{}, &fakeWeeklyReviews{}), http.MethodGet, "/readyz", nil)
	if !hasDeadline || remaining > readyTimeout {
		t.Fatalf("deadline ausente o mayor a %s (restante %s)", readyTimeout, remaining)
	}
}
