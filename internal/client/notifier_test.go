package client

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNotifier_Notify_success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	n := NewNotifier(srv.URL, time.Second)
	err := n.Notify(context.Background(), NotifyPayload{TransferID: 1, PayeeUserID: 2, AmountCents: 100})
	if err != nil {
		t.Fatal(err)
	}
}

func TestNotifier_Notify_errorStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "fail", http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	n := NewNotifier(srv.URL, time.Second)
	err := n.Notify(context.Background(), NotifyPayload{})
	if err == nil {
		t.Fatal("expected error")
	}
}
