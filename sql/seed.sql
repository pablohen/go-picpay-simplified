-- Sample data for local development (matches challenge example IDs 4 and 15).
INSERT INTO users (id, full_name, document, email, password_hash, user_type) VALUES
(1, 'Alice Common', '11111111111', 'alice@example.com', '$2a$10$placeholderhashhhhhhhhhhhhhhhhhh', 'common'),
(2, 'Bob Common', '22222222222', 'bob@example.com', '$2a$10$placeholderhashhhhhhhhhhhhhhhhhh', 'common'),
(3, 'Carol Common', '33333333333', 'carol@example.com', '$2a$10$placeholderhashhhhhhhhhhhhhhhhhh', 'common'),
(4, 'Maria Common', '44444444444', 'maria@example.com', '$2a$10$placeholderhashhhhhhhhhhhhhhhhhh', 'common'),
(15, 'Loja Merchant', '55555555555555', 'loja@example.com', '$2a$10$placeholderhashhhhhhhhhhhhhhhhhh', 'merchant')
ON CONFLICT (id) DO NOTHING;

INSERT INTO wallets (user_id, balance_cents) VALUES
(1, 50000),
(2, 30000),
(3, 10000),
(4, 1000000),
(15, 0)
ON CONFLICT (user_id) DO NOTHING;

SELECT setval(pg_get_serial_sequence('users', 'id'), (SELECT COALESCE(MAX(id), 1) FROM users));
SELECT setval(pg_get_serial_sequence('wallets', 'id'), (SELECT COALESCE(MAX(id), 1) FROM wallets));
