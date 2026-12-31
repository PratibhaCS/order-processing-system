FROM golang:1.25-alpine AS builder
WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /order-api ./cmd/server
FROM alpine:3.20
RUN adduser -D -H appuser
USER appuser
COPY --from=builder /order-api /order-api
EXPOSE 8080
ENTRYPOINT ["/order-api"]
