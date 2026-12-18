.PHONY: generate run test test-integration test-race start stop status connect \
	migrate migrate-down migrate-down-all migrate-status lint fmt

generate:
	mkdir -p internal/generated
	go tool oapi-codegen \
		-config oapi-codegen.yaml \
		-o internal/generated/api.gen.go \
		contracts/openapi/trip-service.openapi.yaml
	protoc \
		-I contracts/proto \
		--plugin=protoc-gen-go="$$(go tool -n protoc-gen-go)" \
		--plugin=protoc-gen-go-grpc="$$(go tool -n protoc-gen-go-grpc)" \
		--go_out=internal/generated \
		--go_opt=paths=source_relative \
		--go_opt=Mpush/v1/push.proto=github.com/exf1kzz/go-labs-avito/internal/generated/push/v1 \
		--go-grpc_out=internal/generated \
		--go-grpc_opt=paths=source_relative \
		--go-grpc_opt=Mpush/v1/push.proto=github.com/exf1kzz/go-labs-avito/internal/generated/push/v1 \
		contracts/proto/trip/v1/trip_service.proto \
		contracts/proto/push/v1/push.proto
	go generate ./internal/usecase/trip/... ./internal/http/trip/... ./internal/grpc/... ./internal/gateway/... ./internal/worker/... ./internal/infra/telemetry/... ./internal/infra/kafka/... ./internal/consumer/...

run:
	set -a; . ./.env.example; . ./.env; set +a; go run ./cmd/service

test:
	go test -race -count=2 -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -1

test-integration:
	set -a; . ./.env.example; . ./.env; set +a; go test -race -count=2 -p 1 -tags=integration ./internal/repository/... ./internal/consumer/... ./internal/worker/...

test-race: test

start:
	tripgoctl environment start

stop:
	tripgoctl environment stop

status:
	tripgoctl environment status

connect:
	tripgoctl connect

migrate:
	set -a; . ./.env; set +a; go tool goose -dir migrations postgres "$$DATABASE_URL" up

migrate-down:
	set -a; . ./.env; set +a; go tool goose -dir migrations postgres "$$DATABASE_URL" down

migrate-down-all:
	set -a; . ./.env; set +a; go tool goose -dir migrations postgres "$$DATABASE_URL" down-to 0

migrate-status:
	set -a; . ./.env; set +a; go tool goose -dir migrations postgres "$$DATABASE_URL" status

lint:
	golangci-lint run ./...

fmt:
	golangci-lint fmt ./...