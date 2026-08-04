.PHONY: test test-race test-integration coverage coverage-check

test:
	go test ./...

test-race:
	go test -race ./...

test-integration:
	go test -tags=integration -count=1 ./internal/repository

coverage:
	go test ./... -coverprofile=coverage.out
	go tool cover -html=coverage.out -o coverage.html

coverage-check:
	go test ./internal/service -coverprofile=service.cover
	go run ./cmd/coveragecheck -profile service.cover -minimum 85
