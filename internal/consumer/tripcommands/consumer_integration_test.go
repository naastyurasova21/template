//go:build integration

package tripcommands_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	kafkago "github.com/segmentio/kafka-go"

	"github.com/naastyurasova21/template/internal/config"
	"github.com/naastyurasova21/template/internal/consumer/tripcommands"
	"github.com/naastyurasova21/template/internal/db"
	"github.com/naastyurasova21/template/internal/infra/kafka"
	"github.com/naastyurasova21/template/internal/infra/postgres/transaction"
	"github.com/naastyurasova21/template/internal/infra/telemetry"
	"github.com/naastyurasova21/template/internal/repository/inbox"
	repotrip "github.com/naastyurasova21/template/internal/repository/trip"
	"github.com/naastyurasova21/template/internal/usecase/trip/create"
)

const integrationTimeout = 30 * time.Second

type integrationCommandMetrics struct {
	results chan string
}

func (m *integrationCommandMetrics) IncCommandsConsumed(
	_ context.Context,
	result string,
) {
	m.results <- result
}

func TestConsumerIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(
		context.Background(),
		integrationTimeout,
	)
	defer cancel()

	if err := godotenv.Load("../../../.env"); err != nil {
		t.Logf("warning: could not load .env: %v", err)
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}

	pool, err := db.NewPool(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(pool.Close)

	suffix := uuid.NewString()

	topic := "trip.commands.integration." + suffix
	dlqTopic := topic + ".dlq"
	groupID := "trip-service-integration-" + suffix

	createIntegrationTopics(t, ctx, cfg.BrokerBrokers, topic, dlqTopic)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	appMetrics, err := telemetry.NewMetrics()
	if err != nil {
		t.Fatal(err)
	}

	txManager := transaction.New(pool)
	tripRepo := repotrip.New(pool, cfg.DatabaseQueryTimeout)
	inboxRepo := inbox.New(pool, cfg.DatabaseQueryTimeout)

	createUC := create.New(tripRepo, txManager, appMetrics, logger)

	handler := tripcommands.New(inboxRepo, txManager, createUC)

	dlq, err := kafka.NewDLQPublisher(cfg.BrokerBrokers, dlqTopic)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := dlq.Close(); err != nil {
			t.Error(err)
		}
	})

	commandMetrics := &integrationCommandMetrics{
		results: make(chan string, 10),
	}

	messageHandler := tripcommands.NewMessageHandler(
		handler,
		dlq,
		logger,
		commandMetrics,
	)

	consumer := kafka.NewConsumer(
		cfg.BrokerBrokers,
		topic,
		groupID,
		messageHandler,
	)

	driverID := uuid.New()
	userID := uuid.New()
	commandID := uuid.New()
	invalidDriverID := uuid.New()
	invalidCommandID := uuid.New()

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(
			context.Background(),
			5*time.Second,
		)
		defer cleanupCancel()

		_, err := pool.Exec(
			cleanupCtx,
			"DELETE FROM trips WHERE driver_id IN ($1, $2)",
			driverID,
			invalidDriverID,
		)
		if err != nil {
			t.Errorf("cleanup trips: %v", err)
		}
	})

	consumerCtx, stopConsumer := context.WithCancel(context.Background())
	consumerDone := make(chan error, 1)

	go func() {
		consumerDone <- consumer.Run(consumerCtx)
	}()

	t.Cleanup(func() {
		stopConsumer()

		select {
		case err := <-consumerDone:
			if err != nil {
				t.Errorf("stop consumer: %v", err)
			}
		case <-time.After(20 * time.Second):
			t.Error("consumer did not stop")
		}
	})

	writer := &kafkago.Writer{
		Addr:         kafkago.TCP(cfg.BrokerBrokers...),
		Topic:        topic,
		Balancer:     &kafkago.Hash{},
		RequiredAcks: kafkago.RequireAll,
		BatchTimeout: 10 * time.Millisecond,
		WriteTimeout: 5 * time.Second,
	}

	t.Cleanup(func() {
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
	})

	validCommand := integrationCommandJSON(
		t,
		commandID,
		userID,
		driverID,
		55.75,
	)

	message := kafkago.Message{
		Key:   []byte(driverID.String()),
		Value: validCommand,
	}

	t.Run("CreateTrip", func(t *testing.T) {
		if err := writer.WriteMessages(ctx, message); err != nil {
			t.Fatal(err)
		}

		waitIntegrationResult(t, ctx, commandMetrics.results, "ok")

		assertIntegrationTrip(t, ctx, pool, commandID, driverID)
	})

	t.Run("DuplicateCommand", func(t *testing.T) {
		if err := writer.WriteMessages(ctx, message); err != nil {
			t.Fatal(err)
		}

		waitIntegrationResult(t, ctx, commandMetrics.results, "duplicate")

		assertIntegrationTrip(t, ctx, pool, commandID, driverID)
	})

	t.Run("InvalidCommandToDLQ", func(t *testing.T) {
		invalidCommand := integrationCommandJSON(
			t,
			invalidCommandID,
			userID,
			invalidDriverID,
			150,
		)

		err := writer.WriteMessages(ctx, kafkago.Message{
			Key:   []byte(invalidDriverID.String()),
			Value: invalidCommand,
		})
		if err != nil {
			t.Fatal(err)
		}

		waitIntegrationResult(t, ctx, commandMetrics.results, "dlq")

		assertIntegrationDLQ(
			t,
			ctx,
			cfg.BrokerBrokers,
			dlqTopic,
			invalidDriverID,
			invalidCommand,
		)

		var tripsCount, commandsCount int

		err = pool.QueryRow(ctx, `
			SELECT
				(SELECT COUNT(*) FROM trips WHERE driver_id = $1),
				(SELECT COUNT(*) FROM processed_commands WHERE command_id = $2)
		`, invalidDriverID, invalidCommandID).Scan(
			&tripsCount,
			&commandsCount,
		)
		if err != nil {
			t.Fatal(err)
		}

		if tripsCount != 0 || commandsCount != 0 {
			t.Errorf(
				"invalid command created data: trips=%d, commands=%d",
				tripsCount,
				commandsCount,
			)
		}
	})
}

func createIntegrationTopics(
	t *testing.T,
	ctx context.Context,
	brokers []string,
	topic string,
	dlqTopic string,
) {
	t.Helper()

	conn, err := kafkago.DialContext(ctx, "tcp", brokers[0])
	if err != nil {
		t.Fatal(err)
	}

	defer conn.Close()

	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(
			context.Background(),
			10*time.Second,
		)
		defer cancel()

		cleanupConn, err := kafkago.DialContext(
			cleanupCtx,
			"tcp",
			brokers[0],
		)
		if err != nil {
			t.Error(err)
			return
		}

		defer cleanupConn.Close()

		if err := cleanupConn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
			t.Error(err)
			return
		}

		if err := cleanupConn.DeleteTopics(topic, dlqTopic); err != nil {
			t.Errorf("delete integration topics: %v", err)
		}
	})

	err = conn.CreateTopics(
		kafkago.TopicConfig{
			Topic:             topic,
			NumPartitions:     3,
			ReplicationFactor: 1,
		},
		kafkago.TopicConfig{
			Topic:             dlqTopic,
			NumPartitions:     1,
			ReplicationFactor: 1,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	waitIntegrationTopic(t, ctx, brokers, topic, 3)
	waitIntegrationTopic(t, ctx, brokers, dlqTopic, 1)
}

func integrationCommandJSON(
	t *testing.T,
	commandID uuid.UUID,
	userID uuid.UUID,
	driverID uuid.UUID,
	latitude float64,
) []byte {
	t.Helper()

	value, err := json.Marshal(map[string]any{
		"command_id": commandID.String(),
		"user_id":    userID.String(),
		"driver_id":  driverID.String(),
		"start_point": map[string]float64{
			"latitude":  latitude,
			"longitude": 37.61,
		},
		"end_point": map[string]float64{
			"latitude":  55.76,
			"longitude": 37.63,
		},
		"price":     1500,
		"issued_at": time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}

	return value
}

func waitIntegrationResult(
	t *testing.T,
	ctx context.Context,
	results <-chan string,
	expected string,
) {
	t.Helper()

	select {
	case result := <-results:
		if result != expected {
			t.Fatalf("result = %s, want %s", result, expected)
		}
	case <-ctx.Done():
		t.Fatalf("waiting for result %s: %v", expected, ctx.Err())
	}
}

func assertIntegrationTrip(
	t *testing.T,
	ctx context.Context,
	pool *pgxpool.Pool,
	commandID uuid.UUID,
	driverID uuid.UUID,
) {
	t.Helper()

	var tripID uuid.UUID

	err := pool.QueryRow(ctx, `
		SELECT trip_id
		FROM processed_commands
		WHERE command_id = $1
	`, commandID).Scan(&tripID)
	if err != nil {
		t.Fatal(err)
	}

	var tripsCount, historyCount, commandsCount int

	err = pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM trips WHERE driver_id = $1),
			(SELECT COUNT(*) FROM trip_status_history WHERE trip_id = $2),
			(SELECT COUNT(*) FROM processed_commands WHERE command_id = $3)
	`, driverID, tripID, commandID).Scan(
		&tripsCount,
		&historyCount,
		&commandsCount,
	)
	if err != nil {
		t.Fatal(err)
	}

	if tripsCount != 1 || historyCount != 1 || commandsCount != 1 {
		t.Fatalf(
			"unexpected counts: trips=%d, history=%d, commands=%d",
			tripsCount,
			historyCount,
			commandsCount,
		)
	}

	var status string

	err = pool.QueryRow(ctx, `
		SELECT status
		FROM trips
		WHERE id = $1 AND driver_id = $2
	`, tripID, driverID).Scan(&status)
	if err != nil {
		t.Fatal(err)
	}

	if status != "active" {
		t.Errorf("status = %s, want active", status)
	}
}

func assertIntegrationDLQ(
	t *testing.T,
	ctx context.Context,
	brokers []string,
	topic string,
	driverID uuid.UUID,
	expectedValue []byte,
) {
	t.Helper()

	reader := kafkago.NewReader(kafkago.ReaderConfig{
		Brokers:   brokers,
		Topic:     topic,
		Partition: 0,
		MinBytes:  1,
		MaxBytes:  10e6,
		MaxWait:   time.Second,
	})

	defer reader.Close()

	message, err := reader.FetchMessage(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if string(message.Key) != driverID.String() {
		t.Error("DLQ did not preserve original key")
	}

	if string(message.Value) != string(expectedValue) {
		t.Error("DLQ did not preserve original value")
	}

	headers := make(map[string]string)

	for _, header := range message.Headers {
		headers[header.Key] = string(header.Value)
	}

	if headers["dlq.reason"] != "invalid_command" {
		t.Errorf("unexpected DLQ reason: %s", headers["dlq.reason"])
	}

	for _, key := range []string{
		"dlq.error",
		"dlq.occurred_at",
		"dlq.original_topic",
		"dlq.original_partition",
		"dlq.original_offset",
	} {
		if headers[key] == "" {
			t.Errorf("missing DLQ header: %s", key)
		}
	}
}

func waitIntegrationTopic(
	t *testing.T,
	ctx context.Context,
	brokers []string,
	topic string,
	expectedPartitions int,
) {
	t.Helper()

	client := &kafkago.Client{
		Addr:    kafkago.TCP(brokers...),
		Timeout: 5 * time.Second,
	}

	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()

	for {
		response, err := client.Metadata(ctx, &kafkago.MetadataRequest{
			Topics: []string{topic},
		})

		if err == nil {
			for _, metadata := range response.Topics {
				if metadata.Name != topic ||
					metadata.Error != nil ||
					len(metadata.Partitions) != expectedPartitions {
					continue
				}

				ready := true

				for _, partition := range metadata.Partitions {
					if partition.Error != nil || partition.Leader.ID < 0 {
						ready = false
						break
					}
				}

				if ready {
					return
				}
			}
		}

		select {
		case <-ctx.Done():
			t.Fatalf("topic %s is not ready: %v", topic, ctx.Err())
		case <-ticker.C:
		}
	}
}
