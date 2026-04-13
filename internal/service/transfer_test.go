package service

import (
	"testing"

	"go-picpay-simplified/internal/db"
)

func TestSplitPayerPayee(t *testing.T) {
	payerID := int64(4)
	payeeID := int64(15)
	rows := []db.GetWalletsForTransferRow{
		{UserID: payerID, WalletID: 1, BalanceCents: 100, UserType: "common"},
		{UserID: payeeID, WalletID: 2, BalanceCents: 0, UserType: "merchant"},
	}
	p, q, err := splitPayerPayee(rows, payerID, payeeID)
	if err != nil {
		t.Fatal(err)
	}
	if p.UserID != payerID || q.UserID != payeeID {
		t.Fatalf("got payer %d payee %d", p.UserID, q.UserID)
	}

	_, _, err = splitPayerPayee(rows[:1], payerID, payeeID)
	if err != ErrUserNotFound {
		t.Fatalf("want ErrUserNotFound, got %v", err)
	}
}

func TestValidatePayer(t *testing.T) {
	common := &db.GetWalletsForTransferRow{UserType: string(db.UserTypeCommon), BalanceCents: 100}
	if err := validatePayer(common, 50); err != nil {
		t.Fatal(err)
	}
	if err := validatePayer(common, 200); err != ErrInsufficientFunds {
		t.Fatalf("want insufficient funds, got %v", err)
	}
	merch := &db.GetWalletsForTransferRow{UserType: string(db.UserTypeMerchant), BalanceCents: 1000}
	if err := validatePayer(merch, 1); err != ErrMerchantCannotPay {
		t.Fatalf("want merchant cannot pay, got %v", err)
	}
}

func TestIdemFingerprintMatches(t *testing.T) {
	idem := db.GetTransferIdempotencyForUpdateRow{PayerID: 1, PayeeID: 2, AmountCents: 100}
	if !idemFingerprintMatches(idem, 1, 2, 100) {
		t.Fatal("expected match")
	}
	if idemFingerprintMatches(idem, 1, 2, 99) {
		t.Fatal("amount mismatch should not match")
	}
}
