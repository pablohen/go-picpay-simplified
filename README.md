# PicPay Simplificado (Go)

REST API for the PicPay-style transfer flow: **Gin**, **PostgreSQL**, **sqlc**, **pgx**, **Swagger**, plus optional **Air** for live reload.

## Requirements

- Go 1.26+
- Docker (optional, for local PostgreSQL)
- Tooling used by the Makefile:
  - [sqlc](https://docs.sqlc.dev) — `sqlc generate`
  - [swag](https://github.com/swaggo/swag) — `swag init` (OpenAPI/Swagger docs)
  - [Air](https://github.com/air-verse/air) — `make dev` (install with `go install github.com/air-verse/air@latest`)

## Quick start

1. Start the database and apply schema + seed:

   ```bash
   docker compose up -d
   ```

2. Configure the app (copy and edit):

   ```bash
   cp .env.example .env
   ```

   `DATABASE_URL` must point at your Postgres instance. The compose file uses user `picpay`, password `picpay`, database `picpay` on port `5432`, matching [`.env.example`](.env.example).

3. Run the server:

   ```bash
   make run
   ```

   Or with live reload:

   ```bash
   make dev
   ```

4. Open Swagger UI: [http://localhost:8080/swagger/index.html](http://localhost:8080/swagger/index.html) (adjust host/port if you change `HTTP_ADDR`).

## API

### `GET /health`

Liveness: returns `{"status":"ok"}` (no database check).

### `GET /ready`

Readiness: pings PostgreSQL; returns **503** if the database is unreachable.

### `GET /users/:userId/wallet`

Returns `user_id`, `balance_cents`, and `user_type` for the wallet. **404** if the user has no wallet row.

### `GET /users/:userId/transfers`

Lists transfers where the user is payer or payee, newest first. Query: `limit` (default 20, max 100), `offset` (default 0).

### `GET /transfers/:id`

Returns a single transfer by id. **404** if missing.

### `POST /transfer`

Headers:

- **`Content-Type`**: `application/json`
- **`Idempotency-Key`**: **required.** Unique value per logical transfer (a UUID is fine). Max length **255** characters. Retries must send the **same** key and JSON body; the server returns **200** with the original transfer id and does not move money or notify again. The same key with a **different** payer, payee, or amount returns **409**.

Body:

```json
{
  "value": 100.0,
  "payer": 4,
  "payee": 15
}
```

Responses:

| Status | Meaning |
|--------|---------|
| **201** | First successful completion for this idempotency key and body. Body: `{ "id": <transfer_id> }`. |
| **200** | Replay: same key and body as an earlier success. Same JSON shape. |
| **400** | Validation error, missing `Idempotency-Key`, or key too long. |

Example:

```bash
curl -s -w '\n%{http_code}\n' -X POST http://localhost:8080/transfer \
  -H 'Content-Type: application/json' \
  -H "Idempotency-Key: $(uuidgen)" \
  -d '{"value":100.0,"payer":4,"payee":15}'
```

Replay the same request (same header value and body) to get **200** and the same `id`.

The seed data includes users **4** (common, with balance) and **15** (merchant) so this payload works against a fresh `docker compose` database.

## Environment variables

| Variable | Description |
|----------|-------------|
| `DATABASE_URL` | **Required.** Postgres connection string (e.g. from `.env.example`). |
| `HTTP_ADDR` | Listen address (default `:8080`). |
| `AUTHORIZE_URL` | GET mock for the external authorizer (default `https://util.devi.tools/api/v2/authorize`). |
| `NOTIFY_URL` | POST mock for notifications (default `https://util.devi.tools/api/v1/notify`). |

On startup, the server loads a `.env` file from the current working directory when present ([`github.com/joho/godotenv`](https://github.com/joho/godotenv)). Variables already set in the process environment are not overwritten. That applies to `make run`, `go run ./cmd/server`, and `make dev` (Air also lists `.env` in [`.air.toml`](.air.toml), but loading inside Go avoids relying on the runner to pass variables through).

## Makefile targets

| Target | Purpose |
|--------|---------|
| `make run` | Run `go run ./cmd/server` |
| `make dev` | Run Air with [`.air.toml`](.air.toml) |
| `make test` | `go test -race ./...` (integration test in `internal/service` needs Docker for Testcontainers) |
| `make sqlc` | Regenerate [`internal/db`](internal/db) from [`sql/`](sql/) |
| `make swag` | Regenerate [`docs/`](docs) from handler annotations |

## Design notes

- **Idempotency**: each logical transfer uses a unique `Idempotency-Key`. The row is inserted under the transfer transaction; the same key with the same `(payer, payee, amount)` replays without debiting again (**200**). A different triple for the same key returns **409**.
- **Notify**: the external notify call runs **after** the DB commit (asynchronously). If notify fails, the transfer still stands; errors are logged as structured logs (`notify payee failed`).

## Project layout

- [`cmd/server`](cmd/server) — HTTP entrypoint, routes, graceful shutdown; ensures `transfer_idempotency` exists on startup (for databases created before that table was added)
- [`internal/handler`](internal/handler) — Gin handlers and request/response types (transfer, read-only wallet/transfers, health)
- [`internal/middleware`](internal/middleware) — request id (`X-Request-ID`) and per-request `slog` logger
- [`internal/service`](internal/service) — Transfer orchestration (transaction, authorize, notify)
- [`internal/client`](internal/client) — HTTP clients for authorize and notify mocks
- [`internal/db`](internal/db) — **Generated** by sqlc (do not edit by hand)
- [`sql/schema.sql`](sql/schema.sql) / [`sql/queries.sql`](sql/queries.sql) — Source of truth for schema and queries
- [`sql/seed.sql`](sql/seed.sql) — Dev seed data (applied by Docker init)

After changing SQL or `sqlc.yaml`, run `make sqlc`. After changing Swag annotations, run `make swag`.
