package service

import (
	"context"
	"fmt"
	"log"
	"time"

	"go-picpay-simplified/internal/client"
	"go-picpay-simplified/internal/db"

	"github.com/jackc/pgx/v5/pgxpool"
)

type TransferService struct {
	pool   *pgxpool.Pool
	q      *db.Queries
	auth   *client.Authorizer
	notify *client.Notifier
}

func NewTransferService(pool *pgxpool.Pool, auth *client.Authorizer, notify *client.Notifier) *TransferService {
	return &TransferService{
		pool:   pool,
		q:      db.New(pool),
		auth:   auth,
		notify: notify,
	}
}

type TransferResult struct {
	TransferID  int64
	AmountCents int64
	PayeeUserID int64
}

func (s *TransferService) Transfer(ctx context.Context, payerID, payeeID, amountCents int64) (TransferResult, error) {
	var zero TransferResult
	if amountCents < 1 {
		return zero, ErrInvalidAmount
	}
	if payerID == payeeID {
		return zero, ErrSelfTransfer
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return zero, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	qtx := s.q.WithTx(tx)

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
			log.Printf("notify payee (transfer_id=%d): %v", res.TransferID, err)
		}
	}()
}
