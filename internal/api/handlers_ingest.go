package api

import (
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

// handleIngest processes POST /api/v1/ingest/{format}.
func (s *Server) handleIngest(w http.ResponseWriter, r *http.Request) {
	format := chi.URLParam(r, "format")

	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	defer r.Body.Close()

	result, err := s.ingestion.Ingest(format, body)
	if err != nil {
		msg := err.Error()
		if strings.Contains(msg, "unknown format") {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
		writeError(w, http.StatusUnprocessableEntity, msg)
		return
	}

	writeEnvelope(w, result, result.Received, result.Inserted, nil)
}
