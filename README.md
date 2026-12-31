# Order Processing System (Go)

A modular-monolith REST API for creating, retrieving, listing, updating and cancelling e-commerce orders. It uses Go, Gin, PostgreSQL and GORM. A background worker promotes `PENDING` orders to `PROCESSING` every five minutes.

## Features

- Create an order containing multiple items; total is calculated by the server.
- Fetch an order and its items by UUID.
- List orders with optional status filter and pagination.
- Cancel only an order that is currently `PENDING`.
- Update status using the permitted lifecycle: `PENDING -> PROCESSING -> SHIPPED -> DELIVERED`; `PENDING -> CANCELLED` is also allowed.
- A ticker-based worker processes pending orders every five minutes (configurable for tests/development).
- Transactional writes, row-level locks, graceful shutdown, health endpoint and structured request logs.

Money values are integer minor units (for example, paise or cents), not floating point. `unit_price: 1250` means 12.50 in a currency with two decimal places. This avoids floating-point rounding errors. The service calculates item subtotals and the order total; client-supplied totals are not accepted.

## Run with Docker

```bash
docker compose up --build
```

API: `http://localhost:8080`; health check: `GET /health`; Swagger UI: `http://localhost:8080/swagger/index.html`. PostgreSQL data is persisted in the `postgres_data` volume. The application runs GORM AutoMigrate at startup. The SQL migration in `migrations/` is also provided for environments that use a migration runner.

## Run locally

Requirements: Go 1.25+ and PostgreSQL 15+.

```bash
cp .env.example .env
# Start PostgreSQL and create database `orders` first.
go mod tidy
go run ./cmd/server
```

The app reads `APP_PORT`, `DATABASE_URL` and `WORKER_INTERVAL`. The default worker interval is `5m`.


## Swagger UI

Interactive API documentation is available at:

```
http://localhost:8080/swagger/index.html
```

You can try all endpoints directly from the browser without using curl. To regenerate docs after handler changes:

```bash
make swagger
```

## API

Base path: `/api/v1`

### Create order

`POST /api/v1/orders`

```json
{
  "customer_id": "customer-123",
  "currency": "INR",
  "items": [
    { "product_id": "SKU-1", "quantity": 2, "unit_price": 12500 },
    { "product_id": "SKU-2", "quantity": 1, "unit_price": 5000 }
  ]
}
```

Returns `201 Created` with the order, generated UUID, calculated total (`30000`) and `PENDING` status.

### Get order

`GET /api/v1/orders/{id}`

### List orders

`GET /api/v1/orders?status=PENDING&limit=20&offset=0`

`status` is optional. Supported values: `PENDING`, `PROCESSING`, `SHIPPED`, `DELIVERED`, `CANCELLED`. Default page size is 20; maximum is 100.

### Update status

`PATCH /api/v1/orders/{id}/status`

```json
{ "status": "SHIPPED" }
```

Only valid forward transitions are accepted. A request that attempts to skip a state or change a terminal state returns `409 Conflict`.

### Cancel order

`PATCH /api/v1/orders/{id}/cancel`

Cancellation is allowed only while status is `PENDING`; otherwise the API returns `409 Conflict`.

### Common responses

- `400 Bad Request`: malformed input, invalid UUID, unsupported filter or invalid order data.
- `404 Not Found`: order does not exist.
- `409 Conflict`: cancellation/status transition violates business rules.
- `500 Internal Server Error`: unexpected server/database failure.

## Background worker and concurrency

The worker uses a `time.Ticker` and runs a database transaction every configured interval. It selects pending rows using PostgreSQL `FOR UPDATE SKIP LOCKED` and updates the selected rows to `PROCESSING` in the same transaction. This prevents two worker instances from claiming the same row and avoids holding locks outside the transaction. A customer cancellation and worker promotion both lock the order row, so only one operation can win; the loser observes the committed status and is rejected or no longer matches the pending selection.

For very large queues, production code should process bounded batches and repeat until no rows remain, with metrics and retry/backoff for transient failures. This exercise implementation processes the pending set in one transaction for simplicity; a batch limit is a sensible next improvement at scale.

## Tests

```bash
go test ./...
go test -race ./...
```

Unit tests cover:
- **Service (87%):** order total calculation, initial status, currency defaulting, missing customer, empty items, invalid quantity, zero unit price, invalid ID formats, max items limit, all status transitions and error propagation for Get/List/Cancel/UpdateStatus/ProcessPending.
- **Handler (91%):** all five endpoints — happy path, bad request body, invalid UUID, not found, conflict responses and status filter validation.
- **Worker (100%):** default interval, context cancellation, tick invocation and error handling.

Integration tests (require PostgreSQL, run with `-tags integration`):

```bash
go test -tags integration ./internal/repository/...
```

These verify row locking, status transitions, `SKIP LOCKED` behaviour and concurrent cancellation/worker races against a real database.


## Design decisions and trade-offs

1. **Modular monolith:** the scope is small and does not need microservices or a message broker. Packages separate transport, business rules, persistence and worker responsibilities.
2. **Repository boundary:** service logic depends on an interface, allowing unit tests to use a fake store.
3. **Atomic creation:** the repository creates the order and its item rows in one GORM transaction.
4. **Server-calculated price total:** total is computed from validated quantity and unit price. In a real store, prices should be loaded from a trusted product catalogue rather than accepted from the customer.
5. **Lifecycle validation:** only explicit transitions are allowed. `CANCELLED` is an additional terminal state needed to represent the cancellation requirement.
6. **Authentication/authorization:** not included because the prompt does not specify an identity provider. A production version should authenticate the customer and derive `customer_id` from the verified identity, rather than trusting the request body. It should also enforce ownership on get/list/cancel.
7. **Shipping/delivery events:** this assignment exposes a status endpoint. In production, shipping-provider events or authorized operations staff would usually drive those transitions.

## AI-assisted development disclosure

The assignment encourages AI-assisted development. The following reflects the tools and prompts actually used:

- **Claude (Anthropic):** discuss requirements, architecture, API contracts, edge cases, scaffold packages, generate handlers/tests, navigate and refactor code, explain unfamiliar sections, and review generated code.
- **Human review:** verified every generated change, ran formatting/tests, inspected SQL and validated business rules. AI output was treated as a draft, not proof of correctness.

## Issues found during review & fixes:

- **Cancellation race:** a naive read-then-update can allow cancellation and worker promotion to race. Corrected by locking the order row in a transaction and checking status while holding the lock.
- **Floating-point totals:** using `float64` for money can introduce rounding errors. Corrected by storing integer minor units.
- **Client-controlled totals:** trusting a submitted total permits tampering. Corrected by calculating it from line items in the service.
- **Invalid transitions:** a generic status update can skip lifecycle steps. Corrected by an explicit transition table.
- **Missing/weak tests:** happy-path-only tests miss invalid quantities and lifecycle rules. Corrected by adding negative tests and recommending PostgreSQL integration tests for locking behavior.

## Scaling considerations

The current implementation is designed for a single-instance deployment. The following changes would be needed to scale:

1. **Horizontal API scaling:** the API is stateless so multiple instances can run behind a load balancer. The database connection pool (`SetMaxOpenConns(25)`) is per-instance — tune based on PostgreSQL's `max_connections`.

2. **Worker scaling:** the worker uses `FOR UPDATE SKIP LOCKED` so multiple instances can run safely in parallel — each claims a different batch of pending rows. No additional coordination is needed.

3. **Batch processing:** `ProcessPending` already processes in batches of 100 rows per transaction. For very high order volumes, reduce the worker interval or run multiple worker instances to drain the queue faster.

4. **Database read replicas:** `List` and `Get` are read-only and could be routed to a read replica to reduce load on the primary. GORM supports this via `ConnPool`.

5. **Pagination at scale:** `OFFSET`-based pagination degrades on large tables as the DB must scan and discard rows. At scale, switch to cursor-based pagination (paginate by `created_at` + `id`) using the composite index `idx_orders_status_created`.

6. **Caching:** frequently read orders (e.g. by customer dashboard) could be cached in Redis with invalidation on status change, avoiding repeated DB hits.

7. **Observability:** add Prometheus metrics (request latency, worker batch size, error rates) and distributed tracing before scaling out — blind scaling makes debugging harder.

