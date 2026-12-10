package container

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthv1 "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"

	"github.com/naastyurasova21/template/api"
	"github.com/naastyurasova21/template/internal/config"
	"github.com/naastyurasova21/template/internal/consumer/tripcommands"
	"github.com/naastyurasova21/template/internal/db"
	"github.com/naastyurasova21/template/internal/gateway/push"
	tripv1 "github.com/naastyurasova21/template/internal/generated/trip/v1"
	"github.com/naastyurasova21/template/internal/grpc/interceptor"
	grpccreate "github.com/naastyurasova21/template/internal/grpc/trip/create"
	grpcfinish "github.com/naastyurasova21/template/internal/grpc/trip/finish"
	grpcget "github.com/naastyurasova21/template/internal/grpc/trip/get"
	grpcpositioncreate "github.com/naastyurasova21/template/internal/grpc/trip/position/create"
	grpcpositionlist "github.com/naastyurasova21/template/internal/grpc/trip/position/list"
	"github.com/naastyurasova21/template/internal/http/domainerror"
	appMiddleware "github.com/naastyurasova21/template/internal/http/middleware"
	"github.com/naastyurasova21/template/internal/http/service"
	tripcreate "github.com/naastyurasova21/template/internal/http/trip/create"
	tripfinish "github.com/naastyurasova21/template/internal/http/trip/finish"
	tripget "github.com/naastyurasova21/template/internal/http/trip/get"
	trippositioncreate "github.com/naastyurasova21/template/internal/http/trip/position/create"
	trippositionlist "github.com/naastyurasova21/template/internal/http/trip/position/list"
	"github.com/naastyurasova21/template/internal/infra/kafka"
	"github.com/naastyurasova21/template/internal/infra/postgres/transaction"
	"github.com/naastyurasova21/template/internal/infra/telemetry"
	"github.com/naastyurasova21/template/internal/model"
	"github.com/naastyurasova21/template/internal/processor"
	"github.com/naastyurasova21/template/internal/repository/inbox"
	"github.com/naastyurasova21/template/internal/repository/trip"
	usecasecreate "github.com/naastyurasova21/template/internal/usecase/trip/create"
	usecasefinish "github.com/naastyurasova21/template/internal/usecase/trip/finish"
	usecaseget "github.com/naastyurasova21/template/internal/usecase/trip/get"
	usecasepositioncreate "github.com/naastyurasova21/template/internal/usecase/trip/position/create"
	usecasepositionlist "github.com/naastyurasova21/template/internal/usecase/trip/position/list"
	positionspool "github.com/naastyurasova21/template/internal/worker/positions/pool"
	"github.com/naastyurasova21/template/internal/worker/positions/queue"
	"github.com/naastyurasova21/template/internal/worker/positions/scanner"
)

type Container struct {
	Server          *http.Server
	GRPCServer      *grpc.Server
	GRPCHealth      *health.Server
	Pool            *pgxpool.Pool
	PushClient      *push.GRPCClient
	KafkaProducer   *kafka.Producer
	KafkaConsumer   *kafka.Consumer
	KafkaDLQ        *kafka.DLQPublisher
	PositionQueue   *queue.Queue
	PositionScanner *scanner.Scanner
	PositionWorkers *positionspool.Pool
}

func New(ctx context.Context, cfg config.Config, logger *slog.Logger) (*Container, error) {
	pool, err := db.NewPool(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("init db pool: %w", err)
	}
	initialized := false

	defer func() {
		if !initialized {
			pool.Close()
		}
	}()
	appMetrics, err := telemetry.NewMetrics()
	if err != nil {
		return nil, fmt.Errorf("init metrics: %w", err)
	}

	txManager := transaction.New(pool)

	tripRepo := trip.New(pool, cfg.DatabaseQueryTimeout)
	inboxRepo := inbox.New(pool, cfg.DatabaseQueryTimeout)
	positionQueue := queue.New(cfg.PositionQueueSize)
	pushClient, err := push.NewGRPC(cfg.PushGRPCAddr, cfg.PushRequestTimeout)
	if err != nil {
		return nil, fmt.Errorf("init push client: %w", err)
	}
	defer func() {
		if !initialized {
			if err := pushClient.Close(); err != nil {
				logger.Error("close push client", "err", err)
			}
		}
	}()

	measuredPushClient := telemetry.NewMeasuredPushClient(pushClient, appMetrics)
	kafkaProducer, err := kafka.NewProducer(
		cfg.BrokerBrokers,
		cfg.TripEventsTopic,
	)
	if err != nil {
		return nil, fmt.Errorf("init kafka producer: %w", err)
	}

	defer func() {
		if !initialized {
			if err := kafkaProducer.Close(); err != nil {
				logger.Error("close kafka producer", "err", err)
			}
		}
	}()

	measuredEventPublisher := telemetry.NewMeasuredEventPublisher(
		kafkaProducer,
		appMetrics,
		cfg.TripEventsTopic,
	)
	kafkaDLQ, err := kafka.NewDLQPublisher(
		cfg.BrokerBrokers,
		cfg.TripCommandsDLQTopic,
	)
	if err != nil {
		return nil, fmt.Errorf("init kafka dlq publisher: %w", err)
	}

	defer func() {
		if !initialized {
			if err := kafkaDLQ.Close(); err != nil {
				logger.Error("close kafka dlq publisher", "err", err)
			}
		}
	}()

	positionProcessor, err := processor.New(
		tripRepo,
		measuredPushClient,
		cfg.PositionStaleAfter,
	)
	if err != nil {
		return nil, fmt.Errorf("init position processor: %w", err)
	}

	positionWorkers, err := positionspool.New(
		positionQueue,
		positionProcessor,
		cfg.PositionWorkers,
		logger,
	)
	if err != nil {
		return nil, err
	}
	positionWorkers.SetPanicRecorder(func(ctx context.Context) {
		appMetrics.IncPositionRequest(ctx, "error")
	})

	if err := telemetry.RegisterPositionGauges(positionQueue, positionWorkers); err != nil {
		return nil, fmt.Errorf("register position gauges: %w", err)
	}
	positionScanner := scanner.New(
		tripRepo,
		cfg.PositionStaleAfter,
		cfg.PositionCheckInterval,
		func(ctx context.Context, staleTrip model.StaleTrip) {
			result := positionQueue.Submit(staleTrip)

			appMetrics.IncStaleCheck(ctx, string(result))

			if result == queue.ResultDropped {
				logger.WarnContext(
					ctx,
					"position queue is full, task dropped",
					"trip_id", staleTrip.TripID,
					"result", result,
				)
			} else {
				logger.DebugContext(
					ctx,
					"position queue submission",
					"trip_id", staleTrip.TripID,
					"result", result,
				)
			}
		},
		logger,
	)

	createUC := usecasecreate.New(tripRepo, txManager, appMetrics, logger)
	commandHandler := tripcommands.New(
		inboxRepo,
		txManager,
		createUC,
	)

	messageHandler := tripcommands.NewMessageHandler(
		commandHandler,
		kafkaDLQ,
		logger,
		appMetrics,
	)

	kafkaConsumer := kafka.NewConsumer(
		cfg.BrokerBrokers,
		cfg.TripCommandsTopic,
		cfg.ConsumerGroup,
		messageHandler,
	).WithMetrics(appMetrics)

	getUC := usecaseget.New(tripRepo)
	finishUC := usecasefinish.New(
		tripRepo,
		txManager,
		appMetrics,
		logger,
		measuredEventPublisher,
	)
	positionCreateUC := usecasepositioncreate.New(
		tripRepo,
		txManager,
		positionQueue,
		appMetrics,
	)
	positionListUC := usecasepositionlist.New(tripRepo)
	grpcImpl := &grpcServerImpl{
		create:         grpccreate.New(createUC),
		get:            grpcget.New(getUC),
		finish:         grpcfinish.New(finishUC),
		positionCreate: grpcpositioncreate.New(positionCreateUC),
		positionList:   grpcpositionlist.New(positionListUC),
	}

	createHandler := tripcreate.New(createUC, logger)
	getHandler := tripget.New(getUC, logger)
	finishHandler := tripfinish.New(finishUC, logger)
	positionCreateHandler := trippositioncreate.New(positionCreateUC, logger)
	positionListHandler := trippositionlist.New(positionListUC, logger)
	serviceHandler := service.New(pool, cfg.DatabaseQueryTimeout)

	serverImpl := &serverImpl{
		create:         createHandler,
		get:            getHandler,
		finish:         finishHandler,
		positionCreate: positionCreateHandler,
		positionList:   positionListHandler,
		service:        serviceHandler,
	}

	router := chi.NewRouter()
	router.Use(
		appMiddleware.Recover(logger),
		appMiddleware.Tracing(),
		appMiddleware.Logging(logger),
		appMiddleware.Metrics(),
	)

	apiHandler := api.HandlerWithOptions(serverImpl, api.ChiServerOptions{
		BaseRouter:       router,
		ErrorHandlerFunc: domainerror.ErrorHandler,
	})

	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           apiHandler,
		ReadTimeout:       10 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	grpcMetrics, err := interceptor.Metrics()
	if err != nil {
		return nil, fmt.Errorf("init grpc metrics: %w", err)
	}

	grpcServer := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			interceptor.Tracing(),
			interceptor.Logging(logger),
			grpcMetrics,
			interceptor.Recover(logger),
		),
	)

	tripv1.RegisterTripServiceServer(grpcServer, grpcImpl)

	grpcHealth := health.NewServer()
	healthv1.RegisterHealthServer(grpcServer, grpcHealth)

	grpcHealth.SetServingStatus(
		"",
		healthv1.HealthCheckResponse_SERVING,
	)

	grpcHealth.SetServingStatus(
		tripv1.TripService_ServiceDesc.ServiceName,
		healthv1.HealthCheckResponse_SERVING,
	)

	reflection.Register(grpcServer)

	initialized = true

	return &Container{
		Server:          httpServer,
		GRPCServer:      grpcServer,
		GRPCHealth:      grpcHealth,
		Pool:            pool,
		PushClient:      pushClient,
		KafkaProducer:   kafkaProducer,
		KafkaConsumer:   kafkaConsumer,
		KafkaDLQ:        kafkaDLQ,
		PositionQueue:   positionQueue,
		PositionScanner: positionScanner,
		PositionWorkers: positionWorkers,
	}, nil
}
