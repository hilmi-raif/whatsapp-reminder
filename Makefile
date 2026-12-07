.PHONY: run test test-go test-web test-e2e lint vet build hash clean

run:
	go run ./cmd/api

test: lint test-go test-web test-e2e

test-go:
	go test -race -coverprofile=coverage.out ./cmd/api ./internal/... ./scripts/genhash
	go tool cover -func=coverage.out | tail -n 1

test-web:
	npm run test:unit

test-e2e:
	npm run test:e2e

lint:
	test -z "$$(gofmt -l cmd internal scripts web)"
	go vet ./...
	npm run lint

vet:
	go vet ./...

build:
	go build -trimpath -ldflags="-s -w" -o bin/whatsapp-reminder ./cmd/api

hash:
	@test -n "$(PASS)" || (echo "Usage: make hash PASS=your_password" && exit 1)
	go run ./scripts/genhash "$(PASS)"

clean:
	rm -rf bin/ coverage.out test-results/ playwright-report/
