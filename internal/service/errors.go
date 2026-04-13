package service

import "errors"

var (
	ErrInvalidAmount        = errors.New("invalid transfer amount")
	ErrSelfTransfer         = errors.New("payer and payee must be different")
	ErrUserNotFound         = errors.New("payer or payee not found")
	ErrMerchantCannotPay    = errors.New("merchants cannot send money")
	ErrInsufficientFunds    = errors.New("insufficient funds")
	ErrNotAuthorized        = errors.New("transfer not authorized by external service")
	ErrAuthorizeUnavailable = errors.New("authorizer service unavailable")
	ErrIdempotencyConflict  = errors.New("idempotency key already used with a different request")
	ErrWalletNotFound       = errors.New("wallet not found for user")
	ErrTransferNotFound     = errors.New("transfer not found")
)
