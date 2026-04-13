-- name: GetWalletsForTransfer :many
SELECT
    w.id AS wallet_id,
    w.user_id,
    w.balance_cents,
    u.user_type::text AS user_type
FROM wallets w
JOIN users u ON u.id = w.user_id
WHERE w.user_id IN ($1::bigint, $2::bigint)
ORDER BY w.id
FOR UPDATE;

-- name: DebitWallet :execrows
UPDATE wallets
SET balance_cents = balance_cents - $2
WHERE id = $1 AND balance_cents >= $2;

-- name: CreditWallet :exec
UPDATE wallets
SET balance_cents = balance_cents + $2
WHERE id = $1;

-- name: CreateTransfer :one
INSERT INTO transfers (payer_id, payee_id, amount_cents)
VALUES ($1, $2, $3)
RETURNING id, created_at;

-- name: InsertTransferIdempotencyPlaceholder :exec
INSERT INTO transfer_idempotency (idempotency_key, payer_id, payee_id, amount_cents)
VALUES ($1, $2, $3, $4)
ON CONFLICT (idempotency_key) DO NOTHING;

-- name: GetTransferIdempotencyForUpdate :one
SELECT
    payer_id,
    payee_id,
    amount_cents,
    transfer_id
FROM transfer_idempotency
WHERE idempotency_key = $1
FOR UPDATE;

-- name: UpdateTransferIdempotencyTransfer :exec
UPDATE transfer_idempotency
SET transfer_id = $2
WHERE idempotency_key = $1 AND transfer_id IS NULL;

-- name: GetWalletByUserID :one
SELECT
    w.id AS wallet_id,
    w.user_id,
    w.balance_cents,
    u.user_type::text AS user_type
FROM wallets w
JOIN users u ON u.id = w.user_id
WHERE w.user_id = $1;

-- name: ListTransfersByUser :many
SELECT
    id,
    payer_id,
    payee_id,
    amount_cents,
    created_at
FROM transfers
WHERE payer_id = sqlc.arg(user_id) OR payee_id = sqlc.arg(user_id)
ORDER BY created_at DESC
LIMIT sqlc.arg(limit_val) OFFSET sqlc.arg(offset_val);

-- name: GetTransferByID :one
SELECT
    id,
    payer_id,
    payee_id,
    amount_cents,
    created_at
FROM transfers
WHERE id = $1;
