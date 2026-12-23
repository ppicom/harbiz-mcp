package harbiz

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
)

const (
	base        = "https://manolito.harbiz.io/api"
	MaxResponse = 16 << 20
)

var (
	ErrUnavailable = errors.New("Harbiz unavailable, retry later")
	ErrAuth        = errors.New("Harbiz rejected credentials. Replace the client token or set HARBIZ_EMAIL and HARBIZ_PASSWORD")
	ErrMissing     = errors.New("session missing from Harbiz")
	ErrInvalid     = errors.New("unexpected Harbiz response")
	ErrLimit       = errors.New("Harbiz rate limit reached. Retry later")
)

func request(ctx context.Context, transport http.RoundTripper, path, token string, body, out any) error {
	method := http.MethodGet
	var payload io.Reader
	if body != nil {
		if path != "/user/login" && path != "/user/loginClientProfessional" {
			return ErrInvalid
		}
		data, err := json.Marshal(body)
		if err != nil {
			return ErrInvalid
		}
		method, payload = http.MethodPost, bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, payload)
	if err != nil {
		return ErrInvalid
	}
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := http.Client{
		Timeout:       20 * time.Second,
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	res, err := client.Do(req)
	if err != nil {
		return networkError(ctx)
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		data, err := io.ReadAll(io.LimitReader(res.Body, MaxResponse+1))
		if err != nil {
			return networkError(ctx)
		}
		if len(data) > MaxResponse || json.Unmarshal(data, out) != nil {
			return ErrInvalid
		}
		return nil
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrAuth
	case http.StatusNotFound:
		return ErrMissing
	case http.StatusTooManyRequests:
		return ErrLimit
	}
	if res.StatusCode >= 500 || res.StatusCode == http.StatusRequestTimeout {
		return ErrUnavailable
	}
	return ErrInvalid
}

func networkError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return ErrUnavailable
}
