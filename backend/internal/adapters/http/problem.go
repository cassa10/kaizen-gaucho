package http

import (
	"encoding/json"
	"net/http"
)

// problemBase es la base de los type URI.
const problemBase = "https://kaizenc.jocasforge.com.ar/problems/"

// problem es RFC 9457 (application/problem+json) con las extensiones code y request_id.
type problem struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Detail    string `json:"detail"`
	Instance  string `json:"instance"`
	Code      string `json:"code"`
	RequestID string `json:"request_id,omitempty"`
}

func newProblem(r *http.Request, status int, code, detail string) problem {
	return problem{
		Type:      problemBase + code,
		Title:     http.StatusText(status),
		Status:    status,
		Detail:    detail,
		Instance:  r.URL.Path,
		Code:      code,
		RequestID: requestIDFrom(r.Context()),
	}
}

func writeProblem(w http.ResponseWriter, r *http.Request, status int, code, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(newProblem(r, status, code, detail))
}
