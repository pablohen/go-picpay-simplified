package config

import (
	"fmt"
	"os"
	"time"
)

type Config struct {
	DatabaseURL       string
	AuthorizeURL      string
	NotifyURL         string
	HTTPAddr          string
	HTTPClientTimeout time.Duration
}

func Load() (Config, error) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	authURL := os.Getenv("AUTHORIZE_URL")
	if authURL == "" {
		authURL = "https://util.devi.tools/api/v2/authorize"
	}
	notifyURL := os.Getenv("NOTIFY_URL")
	if notifyURL == "" {
		notifyURL = "https://util.devi.tools/api/v1/notify"
	}
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	return Config{
		DatabaseURL:       dbURL,
		AuthorizeURL:      authURL,
		NotifyURL:         notifyURL,
		HTTPAddr:          addr,
		HTTPClientTimeout: 15 * time.Second,
	}, nil
}
