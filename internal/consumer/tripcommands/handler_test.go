package tripcommands_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"

	"github.com/naastyurasova21/template/internal/consumer/tripcommands"
	"github.com/naastyurasova21/template/internal/model"
	"github.com/naastyurasova21/template/internal/model/events"
	"github.com/naastyurasova21/template/internal/usecase/trip/create"
)

func newCommand() events.CreateTripCommand {
	startLat, startLon := 55.75, 37.61
	endLat, endLon := 59.93, 30.31
	price := int64(1450)

	return events.CreateTripCommand{
		CommandID: uuid.New(),
		UserID:    uuid.New(),
		DriverID:  uuid.New(),
		StartPoint: &events.CommandPoint{
			Latitude:  &startLat,
			Longitude: &startLon,
		},
		EndPoint: &events.CommandPoint{
			Latitude:  &endLat,
			Longitude: &endLon,
		},
		Price:    &price,
		IssuedAt: time.Now().UTC(),
	}
}

func TestHandle_Created(t *testing.T) {
	ctrl := gomock.NewController(t)

	inbox := NewMockInboxRepository(ctrl)
	tx := NewMockTxManager(ctrl)
	creator := NewMockTripCreator(ctrl)

	handler := tripcommands.New(inbox, tx, creator)

	command := newCommand()
	tripID := uuid.New()
	committed := false

	tx.EXPECT().
		Do(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
			if err := fn(ctx); err != nil {
				return err
			}

			committed = true

			return nil
		})

	expectedInput := create.Input{
		UserID:   command.UserID,
		DriverID: command.DriverID,
		StartLat: *command.StartPoint.Latitude,
		StartLon: *command.StartPoint.Longitude,
		EndLat:   *command.EndPoint.Latitude,
		EndLon:   *command.EndPoint.Longitude,
		Price:    *command.Price,
	}

	gomock.InOrder(
		inbox.EXPECT().
			Lock(gomock.Any(), command.CommandID).
			Return(nil),
		inbox.EXPECT().
			Exists(gomock.Any(), command.CommandID).
			Return(false, nil),
		creator.EXPECT().
			CreateInTransaction(gomock.Any(), expectedInput).
			Return(&model.Trip{ID: tripID}, nil),
		inbox.EXPECT().
			Save(gomock.Any(), command.CommandID, tripID).
			Return(nil),
		creator.EXPECT().
			RecordCreated(gomock.Any(), tripID).
			Do(func(_ context.Context, _ uuid.UUID) {
				if !committed {
					t.Error("creation recorded before commit")
				}
			}),
	)

	result, err := handler.Handle(context.Background(), command)
	if err != nil {
		t.Fatal(err)
	}

	if result != tripcommands.ResultCreated {
		t.Errorf("unexpected result: %v", result)
	}
}

func TestHandle_Duplicate(t *testing.T) {
	ctrl := gomock.NewController(t)

	inbox := NewMockInboxRepository(ctrl)
	tx := NewMockTxManager(ctrl)
	creator := NewMockTripCreator(ctrl)

	handler := tripcommands.New(inbox, tx, creator)

	command := newCommand()

	tx.EXPECT().
		Do(gomock.Any(), gomock.Any()).
		DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
			return fn(ctx)
		})

	gomock.InOrder(
		inbox.EXPECT().
			Lock(gomock.Any(), command.CommandID).
			Return(nil),
		inbox.EXPECT().
			Exists(gomock.Any(), command.CommandID).
			Return(true, nil),
	)

	result, err := handler.Handle(context.Background(), command)
	if err != nil {
		t.Fatal(err)
	}

	if result != tripcommands.ResultDuplicate {
		t.Errorf("unexpected result: %v", result)
	}
}

func TestHandle_InvalidCommand(t *testing.T) {
	ctrl := gomock.NewController(t)

	handler := tripcommands.New(
		NewMockInboxRepository(ctrl),
		NewMockTxManager(ctrl),
		NewMockTripCreator(ctrl),
	)

	result, err := handler.Handle(
		context.Background(),
		events.CreateTripCommand{},
	)

	if err == nil {
		t.Fatal("expected validation error")
	}

	if result != "" {
		t.Errorf("unexpected result: %v", result)
	}
}

func TestHandle_TransactionErrors(t *testing.T) {
	const (
		stageLock   = "lock"
		stageExists = "exists"
		stageCreate = "create"
		stageSave   = "save"
		stageCommit = "commit"
	)

	stages := []string{
		stageLock,
		stageExists,
		stageCreate,
		stageSave,
		stageCommit,
	}

	for _, stage := range stages {
		t.Run(stage, func(t *testing.T) {
			ctrl := gomock.NewController(t)

			inbox := NewMockInboxRepository(ctrl)
			tx := NewMockTxManager(ctrl)
			creator := NewMockTripCreator(ctrl)

			handler := tripcommands.New(inbox, tx, creator)

			command := newCommand()
			tripID := uuid.New()
			expectedErr := errors.New("operation failed")

			stageError := func(current string) error {
				if stage == current {
					return expectedErr
				}
				return nil
			}

			tx.EXPECT().
				Do(gomock.Any(), gomock.Any()).
				DoAndReturn(func(ctx context.Context, fn func(context.Context) error) error {
					if err := fn(ctx); err != nil {
						return err
					}

					return stageError(stageCommit)
				})

			calls := []any{
				inbox.EXPECT().
					Lock(gomock.Any(), command.CommandID).
					Return(stageError(stageLock)),
			}

			if stage != stageLock {
				calls = append(calls,
					inbox.EXPECT().
						Exists(gomock.Any(), command.CommandID).
						Return(false, stageError(stageExists)),
				)
			}

			if stage != stageLock && stage != stageExists {
				calls = append(calls,
					creator.EXPECT().
						CreateInTransaction(gomock.Any(), gomock.Any()).
						Return(&model.Trip{ID: tripID}, stageError(stageCreate)),
				)
			}

			if stage == stageSave || stage == stageCommit {
				calls = append(calls,
					inbox.EXPECT().
						Save(gomock.Any(), command.CommandID, tripID).
						Return(stageError(stageSave)),
				)
			}

			gomock.InOrder(calls...)

			result, err := handler.Handle(context.Background(), command)

			if !errors.Is(err, expectedErr) {
				t.Errorf("expected %v, got %v", expectedErr, err)
			}

			if result != "" {
				t.Errorf("unexpected result: %v", result)
			}
		})
	}
}
