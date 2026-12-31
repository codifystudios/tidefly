package setup

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type account struct {
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Email     string `json:"email"`
	Password  string `json:"password"`
}

var client = &http.Client{Timeout: 15 * time.Second}

// waitAPI waits until something answers at the address.
func waitAPI(ctx context.Context, api string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, api, http.NoBody)
		if err != nil {
			return err
		}
		resp, err := client.Do(req)
		if err == nil {
			return resp.Body.Close()
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("no answer from %s: %w", api, err)
		case <-time.After(time.Second):
		}
	}
}

// createAdmin makes the first account. It reports false for a plane that has
// one already and keeps it.
func createAdmin(ctx context.Context, api string, a account) (bool, error) {
	if err := waitAPI(ctx, api, time.Minute); err != nil {
		return false, err
	}
	body, err := json.Marshal(a)
	if err != nil {
		return false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, api+"/api/v1/setup/admin", bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated:
		return true, nil
	case http.StatusConflict:
		return false, nil
	}
	return false, fmt.Errorf("the backend answered %s", resp.Status)
}
