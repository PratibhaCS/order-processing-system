.PHONY: run test test-race fmt vet swagger docker-up docker-down
run:
	go run ./cmd/server
test:
	go test ./...
test-race:
	go test -race ./...
fmt:
	gofmt -w .
vet:
	go vet ./...
swagger:
	swag init -g cmd/server/main.go --output docs
docker-up:
	docker compose up --build
docker-down:
	docker compose down
