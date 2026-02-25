package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
)

// Envelope is a generic JSON response wrapper.
type Envelope[T any] struct {
	Data           T                 `json:"data"`
	Meta           *Meta             `json:"meta,omitempty"`
	FiltersApplied map[string]string `json:"filters_applied,omitempty"`
	Error          *string           `json:"error,omitempty"`
}

// Meta holds pagination and request metadata.
type Meta struct {
	Total     int    `json:"total"`
	Filtered  int    `json:"filtered"`
	RequestID string `json:"request_id"`
}

// requestID generates a random hex-encoded request ID (8 bytes = 16 hex chars).
func requestID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// writeJSON marshals v as JSON and writes it with the given status code.
func writeJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		http.Error(w, `{"error":"internal marshal error"}`, http.StatusInternalServerError)
		return
	}
	w.WriteHeader(status)
	w.Write(data)
}

// writeError writes an error envelope with the given status and message.
func writeError(w http.ResponseWriter, status int, msg string) {
	env := Envelope[any]{
		Error: &msg,
	}
	writeJSON(w, status, env)
}

// writeEnvelope writes a full envelope response with data, meta, and applied filters.
func writeEnvelope[T any](w http.ResponseWriter, data T, total, filtered int, filters map[string]string) {
	env := Envelope[T]{
		Data: data,
		Meta: &Meta{
			Total:     total,
			Filtered:  filtered,
			RequestID: requestID(),
		},
		FiltersApplied: filters,
	}
	writeJSON(w, http.StatusOK, env)
}
