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
