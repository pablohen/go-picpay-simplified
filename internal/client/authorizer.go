package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Authorizer struct {
	baseURL string
	client  *http.Client
}

func NewAuthorizer(baseURL string, timeout time.Duration) *Authorizer {
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	return &Authorizer{
		baseURL: baseURL,
		client:  &http.Client{Timeout: timeout},
	}
}

type authorizeResponse struct {
	Status string `json:"status"`
	Data   struct {
		Authorization bool `json:"authorization"`
	} `json:"data"`
}

func (a *Authorizer) Authorize(ctx context.Context) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.baseURL, nil)
	if err != nil {
		return false, err
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return false, fmt.Errorf("authorize request: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return false, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, fmt.Errorf("authorize status %d: %s", resp.StatusCode, string(body))
	}
	var out authorizeResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return false, fmt.Errorf("authorize decode: %w", err)
	}
	return out.Data.Authorization, nil
}
