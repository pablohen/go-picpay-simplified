package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAuthorizer_Authorize_success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","data":{"authorization":true}}`))
	}))
	t.Cleanup(srv.Close)

	a := NewAuthorizer(srv.URL, time.Second)
	ok, err := a.Authorize(context.Background())
	if err != nil || !ok {
		t.Fatalf("got ok=%v err=%v", ok, err)
	}
}

func TestAuthorizer_Authorize_forbidden(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","data":{"authorization":false}}`))
	}))
	t.Cleanup(srv.Close)

	a := NewAuthorizer(srv.URL, time.Second)
	ok, err := a.Authorize(context.Background())
	if err != nil || ok {
		t.Fatalf("expected false, got ok=%v err=%v", ok, err)
	}
}

func TestAuthorizer_Authorize_badStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusBadGateway)
	}))
	t.Cleanup(srv.Close)

	a := NewAuthorizer(srv.URL, time.Second)
	_, err := a.Authorize(context.Background())
	if err == nil {
		t.Fatal("expected error")
	}
}
