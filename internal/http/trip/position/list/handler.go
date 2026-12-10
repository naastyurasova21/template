package list

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/naastyurasova21/template/api"
	"github.com/naastyurasova21/template/internal/http/domainerror"
)

type Handler struct {
	uc     Usecase
	logger *slog.Logger
}

func New(uc Usecase, logger *slog.Logger) *Handler {
	return &Handler{
		uc:     uc,
		logger: logger,
	}
}

func (h *Handler) ListTripPositions(w http.ResponseWriter, r *http.Request, tripID api.TripId) {
	positions, err := h.uc.Execute(r.Context(), tripID)
	if err != nil {
		status, problem := domainerror.Problem(err)

		if status >= http.StatusInternalServerError {
			h.logger.ErrorContext(r.Context(), "list trip positions failed", "err", err)
		}

		domainerror.WriteProblem(w, status, problem)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	_ = json.NewEncoder(w).Encode(toAPIPositions(positions))
}
