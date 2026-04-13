package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go-picpay-simplified/internal/client"
	"go-picpay-simplified/internal/db"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type TransferService struct {
	pool   *pgxpool.Pool
	q      *db.Queries
	auth   *client.Authorizer
	notify *client.Notifier
	log    *slog.Logger
}

func NewTransferService(pool *pgxpool.Pool, auth *client.Authorizer, notify *client.Notifier, logger *slog.Logger) *TransferService {
	if logger == nil {
		logger = slog.Default()
	}
	return &TransferService{
		pool:   pool,
		q:      db.New(pool),
		auth:   auth,
		notify: notify,
		log:    logger,
	}
}

type TransferResult struct {
	TransferID  int64
	AmountCents int64
	PayeeUserID int64
}

// Transfer moves amountCents from payer to payee. idempotencyKey must be non-empty (enforced by the handler).
// The same key with the same (payer, payee, amount) returns the original transfer without side effects; the
// second bool is true when this call was a replay of a prior successful request.
func (s *TransferService) Transfer(ctx context.Context, payerID, payeeID, amountCents int64, idempotencyKey string) (TransferResult, bool, error) {
	var zero TransferResult
	if amountCents < 1 {
		return zero, false, ErrInvalidAmount
	}
	if payerID == payeeID {
		return zero, false, ErrSelfTransfer
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return zero, false, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	qtx := s.q.WithTx(tx)

	replay, res, err := s.reserveTransferIdempotency(ctx, qtx, idempotencyKey, payerID, payeeID, amountCents)
	if err != nil {
		return zero, false, err
	}
	if replay {
		if err := tx.Commit(ctx); err != nil {
			return zero, false, fmt.Errorf("commit: %w", err)
		}
		return res, true, nil
	}

	res, err = s.commitTransfer(ctx, tx, qtx, payerID, payeeID, amountCents, idempotencyKey)
	if err != nil {
		return zero, false, err
	}
	return res, false, nil
}

func (s *TransferService) commitTransfer(
	ctx context.Context,
	tx pgx.Tx,
	qtx *db.Queries,
	payerID, payeeID, amountCents int64,
	idempotencyKey string,
) (TransferResult, error) {
	var zero TransferResult

	rows, err := qtx.GetWalletsForTransfer(ctx, db.GetWalletsForTransferParams{
		Column1: payerID,
		Column2: payeeID,
	})
	if err != nil {
		return zero, fmt.Errorf("get wallets: %w", err)
	}

	payerRow, payeeRow, err := splitPayerPayee(rows, payerID, payeeID)
	if err != nil {
		return zero, err
	}
	if err := validatePayer(payerRow, amountCents); err != nil {
		return zero, err
	}

	if err := s.requireAuthorization(ctx); err != nil {
		return zero, err
	}

	created, err := s.applyLedger(ctx, qtx, payerRow, payeeRow, payerID, payeeID, amountCents)
	if err != nil {
		return zero, err
	}

	tid := created.ID
	if err := qtx.UpdateTransferIdempotencyTransfer(ctx, db.UpdateTransferIdempotencyTransferParams{
		IdempotencyKey: idempotencyKey,
		TransferID:     &tid,
	}); err != nil {
		return zero, fmt.Errorf("idempotency update: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return zero, fmt.Errorf("commit: %w", err)
	}

	res := TransferResult{
		TransferID:  created.ID,
		AmountCents: amountCents,
		PayeeUserID: payeeID,
	}
	s.notifyPayeeAsync(res)
	return res, nil
}

func idemFingerprintMatches(idem db.GetTransferIdempotencyForUpdateRow, payerID, payeeID, amountCents int64) bool {
	return idem.PayerID == payerID && idem.PayeeID == payeeID && idem.AmountCents == amountCents
}

// reserveTransferIdempotency inserts/locks the idempotency row. If replay is true, res is the prior
// transfer and the caller should commit without running the ledger.
func (s *TransferService) reserveTransferIdempotency(
	ctx context.Context,
	qtx *db.Queries,
	key string,
	payerID, payeeID, amountCents int64,
) (replay bool, res TransferResult, err error) {
	var zero TransferResult
	if err := qtx.InsertTransferIdempotencyPlaceholder(ctx, db.InsertTransferIdempotencyPlaceholderParams{
		IdempotencyKey: key,
		PayerID:        payerID,
		PayeeID:        payeeID,
		AmountCents:    amountCents,
	}); err != nil {
		return false, zero, fmt.Errorf("idempotency insert: %w", err)
	}
	idem, err := qtx.GetTransferIdempotencyForUpdate(ctx, key)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, zero, fmt.Errorf("idempotency row missing after insert")
		}
		return false, zero, fmt.Errorf("idempotency lock: %w", err)
	}
	if !idemFingerprintMatches(idem, payerID, payeeID, amountCents) {
		return false, zero, ErrIdempotencyConflict
	}
	if idem.TransferID != nil {
		return true, TransferResult{
			TransferID:  *idem.TransferID,
			AmountCents: amountCents,
			PayeeUserID: payeeID,
		}, nil
	}
	return false, zero, nil
}

func splitPayerPayee(rows []db.GetWalletsForTransferRow, payerID, payeeID int64) (*db.GetWalletsForTransferRow, *db.GetWalletsForTransferRow, error) {
	if len(rows) != 2 {
		return nil, nil, ErrUserNotFound
	}
	var payerRow, payeeRow *db.GetWalletsForTransferRow
	for i := range rows {
		r := &rows[i]
		switch r.UserID {
		case payerID:
			payerRow = r
		case payeeID:
			payeeRow = r
		}
	}
	if payerRow == nil || payeeRow == nil {
		return nil, nil, ErrUserNotFound
	}
	return payerRow, payeeRow, nil
}

func validatePayer(payer *db.GetWalletsForTransferRow, amountCents int64) error {
	if payer.UserType == string(db.UserTypeMerchant) {
		return ErrMerchantCannotPay
	}
	if payer.BalanceCents < amountCents {
		return ErrInsufficientFunds
	}
	return nil
}

func (s *TransferService) requireAuthorization(ctx context.Context) error {
	ok, err := s.auth.Authorize(ctx)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrAuthorizeUnavailable, err)
	}
	if !ok {
		return ErrNotAuthorized
	}
	return nil
}

func (s *TransferService) applyLedger(ctx context.Context, qtx *db.Queries, payer, payee *db.GetWalletsForTransferRow, payerID, payeeID, amountCents int64) (db.CreateTransferRow, error) {
	var zero db.CreateTransferRow

	n, err := qtx.DebitWallet(ctx, db.DebitWalletParams{
		ID:           payer.WalletID,
		BalanceCents: amountCents,
	})
	if err != nil {
		return zero, fmt.Errorf("debit: %w", err)
	}
	if n != 1 {
		return zero, ErrInsufficientFunds
	}

	if err := qtx.CreditWallet(ctx, db.CreditWalletParams{
		ID:           payee.WalletID,
		BalanceCents: amountCents,
	}); err != nil {
		return zero, fmt.Errorf("credit: %w", err)
	}

	created, err := qtx.CreateTransfer(ctx, db.CreateTransferParams{
		PayerID:     payerID,
		PayeeID:     payeeID,
		AmountCents: amountCents,
	})
	if err != nil {
		return zero, fmt.Errorf("create transfer: %w", err)
	}
	return created, nil
}

func (s *TransferService) notifyPayeeAsync(res TransferResult) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		err := s.notify.Notify(ctx, client.NotifyPayload{
			TransferID:  res.TransferID,
			PayeeUserID: res.PayeeUserID,
			AmountCents: res.AmountCents,
		})
		if err != nil {
			s.log.Error("notify payee failed", slog.Int64("transfer_id", res.TransferID), slog.Any("err", err))
		}
	}()
}
