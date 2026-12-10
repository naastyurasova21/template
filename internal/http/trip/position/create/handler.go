package create

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"

	"github.com/naastyurasova21/template/api"
	"github.com/naastyurasova21/template/internal/http/domainerror"
	positioncreate "github.com/naastyurasova21/template/internal/usecase/trip/position/create"
)

type Handler struct {
	uc     Usecase
	logger *slog.Logger
}

func New(uc Usecase, logger *slog.Logger) *Handler {
	return &Handler{uc: uc, logger: logger}
}

func (h *Handler) CreateTripPosition(w http.ResponseWriter, r *http.Request, tripID api.TripId) {
	var raw map[string]json.RawMessage

	dec := json.NewDecoder(r.Body)

	if err := dec.Decode(&raw); err != nil {
		writeProblem(w, "invalid JSON body")
		return
	}

	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		writeProblem(w, "unexpected data after JSON body")
		return
	}

	if raw == nil {
		writeProblem(w, "JSON object required")
		return
	}

	for _, field := range []string{"coordinates", "recorded_at"} {
		value, ok := raw[field]
		if !ok || string(value) == "null" {
			writeProblem(w, "missing required field: "+field)
			return
		}
	}

	var coordinates map[string]json.RawMessage
	if err := json.Unmarshal(raw["coordinates"], &coordinates); err != nil || coordinates == nil {
		writeProblem(w, "invalid field: coordinates")
		return
	}

	for _, field := range []string{"latitude", "longitude"} {
		value, ok := coordinates[field]
		if !ok || string(value) == "null" {
			writeProblem(w, "missing required field: coordinates."+field)
			return
		}
	}

	data, err := json.Marshal(raw)
	if err != nil {
		writeProblem(w, "invalid JSON body")
		return
	}

	var req api.PositionData

	strictDecoder := json.NewDecoder(bytes.NewReader(data))
	strictDecoder.DisallowUnknownFields()

	if err := strictDecoder.Decode(&req); err != nil {
		writeProblem(w, "invalid JSON body")
		return
	}

	saved, err := h.uc.Execute(r.Context(), positioncreate.Input{
		TripID:     tripID,
		Latitude:   req.Coordinates.Latitude,
		Longitude:  req.Coordinates.Longitude,
		RecordedAt: req.RecordedAt,
	})
	if err != nil {
		status, problem := domainerror.Problem(err)
		if status >= http.StatusInternalServerError {
			h.logger.ErrorContext(r.Context(), "create trip position failed", "err", err)
		}
		domainerror.WriteProblem(w, status, problem)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(toAPIPosition(saved))
}

func writeProblem(w http.ResponseWriter, detail string) {
	domainerror.WriteProblem(w, http.StatusBadRequest, api.Problem{
		Type:   "https://tripgo.example/problems/invalid-request",
		Title:  "Invalid request",
		Status: http.StatusBadRequest,
		Detail: &detail,
		Code:   "invalid_request",
	})
}
