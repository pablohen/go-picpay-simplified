package service

import (
	"context"
	"errors"

	"go-picpay-simplified/internal/db"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	DefaultTransferListLimit = 20
	MaxTransferListLimit     = 100
)

type ReadService struct {
	pool *pgxpool.Pool
	q    *db.Queries
}

func NewReadService(pool *pgxpool.Pool) *ReadService {
	return &ReadService{pool: pool, q: db.New(pool)}
}

func (s *ReadService) GetWallet(ctx context.Context, userID int64) (db.GetWalletByUserIDRow, error) {
	var zero db.GetWalletByUserIDRow
	row, err := s.q.GetWalletByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return zero, ErrWalletNotFound
		}
		return zero, err
	}
	return row, nil
}

func (s *ReadService) ListTransfersForUser(ctx context.Context, userID int64, limit, offset int) ([]db.Transfer, error) {
	if limit < 1 {
		limit = DefaultTransferListLimit
	}
	if limit > MaxTransferListLimit {
		limit = MaxTransferListLimit
	}
	if offset < 0 {
		offset = 0
	}
	return s.q.ListTransfersByUser(ctx, db.ListTransfersByUserParams{
		UserID:    userID,
		LimitVal:  int32(limit),
		OffsetVal: int32(offset),
	})
}

func (s *ReadService) GetTransfer(ctx context.Context, id int64) (db.Transfer, error) {
	var zero db.Transfer
	t, err := s.q.GetTransferByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return zero, ErrTransferNotFound
		}
		return zero, err
	}
	return t, nil
}
