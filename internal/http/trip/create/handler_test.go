package create_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"

	"github.com/naastyurasova21/template/api"
	"github.com/naastyurasova21/template/internal/domain/trip"
	"github.com/naastyurasova21/template/internal/http/trip/create"
	"github.com/naastyurasova21/template/internal/model"
	createuc "github.com/naastyurasova21/template/internal/usecase/trip/create"
)

func TestCreateTrip_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockUC := NewMockUsecase(ctrl)
	h := create.New(mockUC, slog.Default())

	body := `{"user_id":"5cb72c04-7650-45c9-a79b-bcdba0631e0c","driver_id":"8860b315-ec86-42eb-a17c-7c163d721ff5","start_point":{"latitude":59.9398,"longitude":30.3146},"end_point":{"latitude":59.929,"longitude":30.3626},"price":1450}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/trips", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	mockUC.EXPECT().Execute(gomock.Any(), gomock.Any()).Return(&model.Trip{
		ID:             uuid.New(),
		UserID:         uuid.MustParse("5cb72c04-7650-45c9-a79b-bcdba0631e0c"),
		DriverID:       uuid.MustParse("8860b315-ec86-42eb-a17c-7c163d721ff5"),
		StartLatitude:  59.9398,
		StartLongitude: 30.3146,
		EndLatitude:    59.929,
		EndLongitude:   30.3626,
		Price:          1450,
		Status:         string(trip.StatusActive),
	}, nil)

	h.CreateTrip(rr, req, api.CreateTripParams{})

	if rr.Code != http.StatusCreated {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusCreated)
	}
	if rr.Header().Get("Location") == "" {
		t.Error("Location header is missing")
	}
}

func TestCreateTrip_InvalidJSON(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockUC := NewMockUsecase(ctrl)
	h := create.New(mockUC, slog.Default())

	req := httptest.NewRequest(http.MethodPost, "/api/v1/trips", bytes.NewBufferString(`{invalid json}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	h.CreateTrip(rr, req, api.CreateTripParams{})

	if rr.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusBadRequest)
	}
}

func TestCreateTrip_InternalError(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockUC := NewMockUsecase(ctrl)
	h := create.New(mockUC, slog.Default())

	body := `{"user_id":"5cb72c04-7650-45c9-a79b-bcdba0631e0c","driver_id":"8860b315-ec86-42eb-a17c-7c163d721ff5","start_point":{"latitude":59.9398,"longitude":30.3146},"end_point":{"latitude":59.929,"longitude":30.3626},"price":1450}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/trips", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	mockUC.EXPECT().Execute(gomock.Any(), gomock.Any()).Return(nil, errors.New("db connection lost"))

	h.CreateTrip(rr, req, api.CreateTripParams{})

	if rr.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rr.Code, http.StatusInternalServerError)
	}
	if bytes.Contains(rr.Body.Bytes(), []byte("db connection lost")) {
		t.Error("response body contains internal error details")
	}
}

func TestCreateTrip_InvalidFields(t *testing.T) {
	const validBody = `{
        "user_id": "5cb72c04-7650-45c9-a79b-bcdba0631e0c",
        "driver_id": "8860b315-ec86-42eb-a17c-7c163d721ff5",
        "start_point": {"latitude": 59.9398, "longitude": 30.3146},
        "end_point": {"latitude": 59.929, "longitude": 30.3626},
        "price": 1450
    }`

	tests := []struct {
		name string
		body string
	}{
		{
			name: "missing user_id",
			body: `{"driver_id":"8860b315-ec86-42eb-a17c-7c163d721ff5",
                "start_point":{"latitude":59,"longitude":30},
                "end_point":{"latitude":59,"longitude":30},"price":100}`,
		},
		{
			name: "missing driver_id",
			body: `{"user_id":"5cb72c04-7650-45c9-a79b-bcdba0631e0c",
                "start_point":{"latitude":59,"longitude":30},
                "end_point":{"latitude":59,"longitude":30},"price":100}`,
		},
		{
			name: "missing price",
			body: `{"user_id":"5cb72c04-7650-45c9-a79b-bcdba0631e0c",
                "driver_id":"8860b315-ec86-42eb-a17c-7c163d721ff5",
                "start_point":{"latitude":59,"longitude":30},
                "end_point":{"latitude":59,"longitude":30}}`,
		},
		{
			name: "missing start_point",
			body: `{"user_id":"5cb72c04-7650-45c9-a79b-bcdba0631e0c",
                "driver_id":"8860b315-ec86-42eb-a17c-7c163d721ff5",
                "end_point":{"latitude":59,"longitude":30},"price":100}`,
		},
		{
			name: "missing end_point",
			body: `{"user_id":"5cb72c04-7650-45c9-a79b-bcdba0631e0c",
                "driver_id":"8860b315-ec86-42eb-a17c-7c163d721ff5",
                "start_point":{"latitude":59,"longitude":30},"price":100}`,
		},
		{
			name: "missing latitude",
			body: `{"user_id":"5cb72c04-7650-45c9-a79b-bcdba0631e0c",
                "driver_id":"8860b315-ec86-42eb-a17c-7c163d721ff5",
                "start_point":{"longitude":30},
                "end_point":{"latitude":59,"longitude":30},"price":100}`,
		},
		{
			name: "missing longitude",
			body: `{"user_id":"5cb72c04-7650-45c9-a79b-bcdba0631e0c",
                "driver_id":"8860b315-ec86-42eb-a17c-7c163d721ff5",
                "start_point":{"latitude":59,"longitude":30},
                "end_point":{"latitude":59},"price":100}`,
		},
		{
			name: "null price",
			body: `{"user_id":"5cb72c04-7650-45c9-a79b-bcdba0631e0c",
                "driver_id":"8860b315-ec86-42eb-a17c-7c163d721ff5",
                "start_point":{"latitude":59,"longitude":30},
                "end_point":{"latitude":59,"longitude":30},"price":null}`,
		},
		{
			name: "unknown field",
			body: validBody[:len(validBody)-1] + `,"unknown":123}`,
		},
		{
			name: "unknown coordinate field",
			body: `{"user_id":"5cb72c04-7650-45c9-a79b-bcdba0631e0c",
                "driver_id":"8860b315-ec86-42eb-a17c-7c163d721ff5",
                "start_point":{"latitude":59,"longitude":30,"extra":1},
                "end_point":{"latitude":59,"longitude":30},"price":100}`,
		},
		{
			name: "two JSON objects",
			body: validBody + ` {}`,
		},
		{
			name: "JSON null",
			body: `null`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mockUC := NewMockUsecase(ctrl)
			h := create.New(mockUC, slog.Default())

			req := httptest.NewRequest(
				http.MethodPost,
				"/api/v1/trips",
				bytes.NewBufferString(tt.body),
			)
			req.Header.Set("Content-Type", "application/json")

			rr := httptest.NewRecorder()
			h.CreateTrip(rr, req, api.CreateTripParams{})

			if rr.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400", rr.Code)
			}

			if got := rr.Header().Get("Content-Type"); got != "application/problem+json" {
				t.Errorf("Content-Type = %q, want application/problem+json", got)
			}

			if !bytes.Contains(rr.Body.Bytes(), []byte(`"code":"invalid_request"`)) {
				t.Errorf("unexpected Problem response: %s", rr.Body.String())
			}
		})
	}
}

func TestCreateTrip_ZeroPriceAllowed(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockUC := NewMockUsecase(ctrl)
	h := create.New(mockUC, slog.Default())

	body := `{
        "user_id": "5cb72c04-7650-45c9-a79b-bcdba0631e0c",
        "driver_id": "8860b315-ec86-42eb-a17c-7c163d721ff5",
        "start_point": {"latitude": 59, "longitude": 30},
        "end_point": {"latitude": 59, "longitude": 30},
        "price": 0
    }`

	mockUC.EXPECT().
		Execute(gomock.Any(), gomock.Any()).
		DoAndReturn(func(_ context.Context, input createuc.Input) (*model.Trip, error) {
			if input.Price != 0 {
				t.Errorf("price = %d, want 0", input.Price)
			}
			return &model.Trip{
				ID:     uuid.New(),
				Status: string(trip.StatusActive),
				Price:  input.Price,
			}, nil
		})

	req := httptest.NewRequest(
		http.MethodPost,
		"/api/v1/trips",
		bytes.NewBufferString(body),
	)

	rr := httptest.NewRecorder()
	h.CreateTrip(rr, req, api.CreateTripParams{})

	if rr.Code != http.StatusCreated {
		t.Errorf("status = %d, want 201", rr.Code)
	}
}
