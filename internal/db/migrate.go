package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// EnsureTransferIdempotencyTable creates transfer_idempotency if missing (e.g. DB from before the table existed).
const ensureTransferIdempotencyTable = `
CREATE TABLE IF NOT EXISTS transfer_idempotency (
    idempotency_key TEXT PRIMARY KEY,
    payer_id BIGINT NOT NULL,
    payee_id BIGINT NOT NULL,
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    transfer_id BIGINT REFERENCES transfers (id)
);
`

func EnsureTransferIdempotencyTable(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, ensureTransferIdempotencyTable); err != nil {
		return fmt.Errorf("ensure transfer_idempotency table: %w", err)
	}
	return nil
}
