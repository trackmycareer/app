package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	requestTimeout = 30 * time.Second
	maxAttempts    = 8
)

// apiError is a non-retryable HTTP failure. The body is the server's message,
// which never contains secrets.
type apiError struct {
	Method string
	Path   string
	Status int
	Body   string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("%s %s: HTTP %d: %s", e.Method, e.Path, e.Status, strings.TrimSpace(e.Body))
}

func isStatus(err error, status int) bool {
	var ae *apiError
	return errors.As(err, &ae) && ae.Status == status
}

type envelope struct {
	Data    json.RawMessage   `json:"data"`
	Awards  []json.RawMessage `json:"awards"`
	Message string            `json:"message"`
}

// apiClient talks to the running API. It holds the access token and the
// refresh token cookie value, and refreshes the access token transparently on
// a 401 (access tokens live 15 minutes; a huge seed can outlast that). The
// refresh cookie is Secure, so a cookie jar would not send it over plain
// http://localhost; it is carried by hand instead.
type apiClient struct {
	base string
	http *http.Client

	mu      sync.Mutex
	access  string
	refresh string

	requests atomic.Int64
	retries  atomic.Int64
	awards   atomic.Int64
}

func newAPIClient(base string) *apiClient {
	return &apiClient{
		base: strings.TrimRight(base, "/"),
		http: &http.Client{Timeout: requestTimeout},
	}
}

func (c *apiClient) token() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.access
}

func (c *apiClient) setTokens(access, refresh string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.access = access
	if refresh != "" {
		c.refresh = refresh
	}
}

// do sends one JSON request and decodes the "data" member of the envelope into
// out (when out is non-nil). It retries network errors and 429s with
// exponential backoff and jitter; every other non-2xx status fails at once so
// real validation bugs are not hidden.
func (c *apiClient) do(ctx context.Context, method, path string, body, out any) error {
	_, err := c.doRaw(ctx, method, path, body, out, true)
	return err
}

func (c *apiClient) doRaw(ctx context.Context, method, path string, body, out any, authed bool) (*http.Response, error) {
	var payload []byte
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("encoding %s %s: %w", method, path, err)
		}
		payload = b
	}

	refreshed := false
	backoff := 250 * time.Millisecond
	for attempt := 1; ; attempt++ {
		usedToken := ""
		if authed {
			usedToken = c.token()
		}
		resp, respBody, err := c.send(ctx, method, path, payload, usedToken)
		c.requests.Add(1)

		retry := false
		wait := backoff
		switch {
		case err != nil:
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			retry = true
		case resp.StatusCode == http.StatusTooManyRequests:
			retry = true
			if s, convErr := strconv.Atoi(resp.Header.Get("Retry-After")); convErr == nil && s > 0 {
				wait = time.Duration(s) * time.Second
			}
		case resp.StatusCode == http.StatusUnauthorized && authed && !refreshed:
			if rErr := c.refreshToken(ctx, usedToken); rErr != nil {
				return nil, fmt.Errorf("%s %s returned 401 and the token refresh failed: %w", method, path, rErr)
			}
			refreshed = true
			continue
		case resp.StatusCode >= 200 && resp.StatusCode < 300:
			if err := decodeEnvelope(respBody, out, &c.awards); err != nil {
				return nil, fmt.Errorf("decoding %s %s: %w", method, path, err)
			}
			return resp, nil
		default:
			return nil, &apiError{Method: method, Path: path, Status: resp.StatusCode, Body: string(respBody)}
		}

		if !retry || attempt >= maxAttempts {
			if err != nil {
				return nil, fmt.Errorf("%s %s after %d attempts: %w", method, path, attempt, err)
			}
			return nil, &apiError{Method: method, Path: path, Status: resp.StatusCode, Body: string(respBody)}
		}
		c.retries.Add(1)
		jitter := time.Duration(rand.Int63n(int64(wait / 2)))
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait + jitter):
		}
		if backoff < 8*time.Second {
			backoff *= 2
		}
	}
}

func (c *apiClient) send(ctx context.Context, method, path string, payload []byte, token string) (*http.Response, []byte, error) {
	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	var rdr io.Reader
	if payload != nil {
		rdr = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(reqCtx, method, c.base+path, rdr)
	if err != nil {
		return nil, nil, fmt.Errorf("building request: %w", err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, nil, fmt.Errorf("reading response: %w", err)
	}
	return resp, b, nil
}

func decodeEnvelope(body []byte, out any, awards *atomic.Int64) error {
	if len(body) == 0 {
		return nil
	}
	var env envelope
	if err := json.Unmarshal(body, &env); err != nil {
		return err
	}
	awards.Add(int64(len(env.Awards)))
	if out == nil || len(env.Data) == 0 {
		return nil
	}
	return json.Unmarshal(env.Data, out)
}

// refreshToken swaps the refresh cookie for a new access token. Concurrent
// workers that all hit a 401 refresh once: the first one in rotates the token
// and the rest see it has already changed.
func (c *apiClient) refreshToken(ctx context.Context, staleAccess string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.access != staleAccess {
		return nil
	}
	if c.refresh == "" {
		return errors.New("no refresh token held")
	}

	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, c.base+"/auth/refresh", nil)
	if err != nil {
		return fmt.Errorf("building refresh request: %w", err)
	}
	req.AddCookie(&http.Cookie{Name: "refresh_token", Value: c.refresh})
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("refreshing token: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("reading refresh response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return &apiError{Method: http.MethodPost, Path: "/auth/refresh", Status: resp.StatusCode, Body: string(b)}
	}
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	var unused atomic.Int64
	if err := decodeEnvelope(b, &tok, &unused); err != nil {
		return fmt.Errorf("decoding refresh response: %w", err)
	}
	if tok.AccessToken == "" {
		return errors.New("refresh response had no access token")
	}
	c.access = tok.AccessToken
	if rt := refreshCookie(resp); rt != "" {
		c.refresh = rt
	}
	return nil
}

func refreshCookie(resp *http.Response) string {
	for _, ck := range resp.Cookies() {
		if ck.Name == "refresh_token" {
			return ck.Value
		}
	}
	return ""
}

// runPool runs fn for every index in [0, n) on at most workers goroutines and
// stops at the first error. Payloads are generated before this is called so
// the seeded random source is never touched concurrently.
func runPool(ctx context.Context, label string, workers, n int, fn func(ctx context.Context, i int) error) error {
	if n == 0 {
		return nil
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		next     atomic.Int64
		done     atomic.Int64
		firstErr error
		errOnce  sync.Once
		wg       sync.WaitGroup
	)
	step := int64(n / 10)
	if step < 1 {
		step = 1
	}

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := int(next.Add(1) - 1)
				if i >= n || ctx.Err() != nil {
					return
				}
				if err := fn(ctx, i); err != nil {
					errOnce.Do(func() {
						firstErr = fmt.Errorf("%s item %d: %w", label, i, err)
						cancel()
					})
					return
				}
				if d := done.Add(1); n >= 200 && d%step == 0 {
					fmt.Printf("  %s: %d/%d\n", label, d, n)
				}
			}
		}()
	}
	wg.Wait()
	return firstErr
}
