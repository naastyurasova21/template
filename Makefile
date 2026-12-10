-include .env
export

.PHONY: help generate generate-proto migrate migrate-down run build tidy lint test test-integration

help:
	@echo "make generate     - generate API code from OpenAPI"
	@echo "make migrate      - apply migrations"
	@echo "make migrate-down - rollback migrations"
	@echo "make run          - build and run the service"
	@echo "make build        - build the binary"
	@echo "make tidy         - go mod tidy"
	@echo "make lint         - run linter"
	@echo "make test         - run unit tests with race detector and coverage"
	@echo "make test-integration - run integration tests with race detector"

generate: generate-proto
	go tool oapi-codegen -generate types,chi-server -package api -o api/api.gen.go contracts/openapi/trip-service.openapi.yaml
	go generate ./internal/usecase/... ./internal/http/trip/... ./internal/grpc/... ./internal/gateway/push/... ./internal/worker/... ./internal/processor/... ./internal/infra/kafka/... ./internal/infra/telemetry/... ./internal/consumer/...
migrate:
	go tool goose -dir migrations postgres "$(DATABASE_URL)" up

migrate-down:
	go tool goose -dir migrations postgres "$(DATABASE_URL)" down

build:
	go build -o bin/trip-service ./cmd/trip-service

run: build
	./bin/trip-service

tidy:
	go mod tidy

lint:
	golangci-lint run

test:
	go test -race -count=2 -cover ./internal/... ./cmd/...

test-integration:
	go test -tags=integration -race -count=2 ./internal/repository/... ./internal/consumer/...

generate-proto:
	mkdir -p internal/generated
	protoc \
		--plugin=protoc-gen-go="$$(go tool -n protoc-gen-go)" \
		--plugin=protoc-gen-go-grpc="$$(go tool -n protoc-gen-go-grpc)" \
		--go_out=internal/generated \
		--go_opt=paths=source_relative \
		--go_opt=Mpush/v1/push.proto=github.com/naastyurasova21/template/internal/generated/push/v1 \
		--go-grpc_out=internal/generated \
		--go-grpc_opt=paths=source_relative \
		--go-grpc_opt=Mpush/v1/push.proto=github.com/naastyurasova21/template/internal/generated/push/v1 \
		-I contracts/proto \
		contracts/proto/trip/v1/trip_service.proto \
		contracts/proto/push/v1/push.proto