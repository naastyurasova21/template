package create

//go:generate go tool mockgen -source contract.go -destination mocks_test.go -package ${GOPACKAGE}_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"

	"github.com/naastyurasova21/template/api"
	"github.com/naastyurasova21/template/internal/http/domainerror"
	"github.com/naastyurasova21/template/internal/usecase/trip/create"
)

type Handler struct {
	uc     Usecase
	logger *slog.Logger
}

func New(uc Usecase, logger *slog.Logger) *Handler {
	return &Handler{uc: uc, logger: logger}
}

func (h *Handler) CreateTrip(w http.ResponseWriter, r *http.Request, _ api.CreateTripParams) {
	var raw map[string]json.RawMessage

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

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

	required := []string{
		"user_id",
		"driver_id",
		"start_point",
		"end_point",
		"price",
	}

	for _, field := range required {
		value, ok := raw[field]
		if !ok || string(value) == "null" {
			writeProblem(w,
				"missing required field: "+field)
			return
		}
	}

	for _, field := range []string{"start_point", "end_point"} {
		var point map[string]json.RawMessage

		if err := json.Unmarshal(raw[field], &point); err != nil || point == nil {
			writeProblem(w,
				"invalid field: "+field)
			return
		}

		for _, coordinate := range []string{"latitude", "longitude"} {
			value, ok := point[coordinate]
			if !ok || string(value) == "null" {
				writeProblem(w,
					"missing required field: "+field+"."+coordinate)
				return
			}
		}
	}

	data, err := json.Marshal(raw)
	if err != nil {
		writeProblem(w, "invalid JSON body")
		return
	}

	var req api.TripData

	strictDecoder := json.NewDecoder(bytes.NewReader(data))
	strictDecoder.DisallowUnknownFields()

	if err := strictDecoder.Decode(&req); err != nil {
		writeProblem(w, "invalid JSON body")
		return
	}

	trip, err := h.uc.Execute(r.Context(), create.Input{
		UserID:   req.UserId,
		DriverID: req.DriverId,
		StartLat: req.StartPoint.Latitude,
		StartLon: req.StartPoint.Longitude,
		EndLat:   req.EndPoint.Latitude,
		EndLon:   req.EndPoint.Longitude,
		Price:    req.Price,
	})
	if err != nil {
		status, problem := domainerror.Problem(err)
		if status >= http.StatusInternalServerError {
			h.logger.ErrorContext(r.Context(), "create trip failed", "err", err)
		}
		domainerror.WriteProblem(w, status, problem)
		return
	}

	w.Header().Set("Location", "/api/v1/trips/"+trip.ID.String())
	writeJSON(w, http.StatusCreated, toAPITrip(trip))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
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
