// Package api talks to the thehappyprogrammer.com HTTP API.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrUnauthorized means the server rejected the stored token: the session expired or was
// revoked from Settings.
var ErrUnauthorized = errors.New("unauthorized")

// StatusError is a non-2xx response other than 401.
type StatusError struct {
	Status  int
	Message string
	// Code is the machine-readable reason /api/cli/* endpoints send, e.g. "pro_required".
	Code string
}

func (e *StatusError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("server returned %d", e.Status)
}

// Client sends JSON requests to the API. Token, when set, goes in the Authorization header.
type Client struct {
	BaseURL   string
	Token     string
	UserAgent string
	HTTP      *http.Client
}

// New returns a client for baseURL with a sensible timeout.
func New(baseURL, userAgent string) *Client {
	return &Client{
		BaseURL:   strings.TrimRight(baseURL, "/"),
		UserAgent: userAgent,
		HTTP:      &http.Client{Timeout: 30 * time.Second},
	}
}

// Host is the base URL's host, e.g. "thehappyprogrammer.com". Tokens are stored per host.
func (c *Client) Host() string {
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Host == "" {
		return c.BaseURL
	}
	return u.Host
}

// Request sends body (if not nil) as JSON and returns the status code and raw response body.
// It does not treat any status as an error: callers that need the body of a 4xx use this.
func (c *Client) Request(ctx context.Context, method, path string, body any) (int, []byte, error) {
	return c.request(ctx, method, path, nil, body)
}

// request is Request with extra headers, such as Idempotency-Key.
func (c *Client) request(ctx context.Context, method, path string, header http.Header, body any) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		reader = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reader)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range header {
		req.Header[k] = v
	}
	req.Header.Set("Accept", "application/json")
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}

	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	res, err := httpClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return 0, nil, ctx.Err()
		}
		return 0, nil, fmt.Errorf("couldn't reach %s: %w", c.Host(), err)
	}
	defer res.Body.Close()

	data, err := io.ReadAll(io.LimitReader(res.Body, 10<<20))
	if err != nil {
		return res.StatusCode, nil, fmt.Errorf("reading response: %w", err)
	}
	return res.StatusCode, data, nil
}

// JSON sends a request and decodes a 2xx response into out (which may be nil).
// A 401 becomes ErrUnauthorized; any other non-2xx becomes a *StatusError.
func (c *Client) JSON(ctx context.Context, method, path string, body, out any) error {
	status, data, err := c.Request(ctx, method, path, body)
	return decode(path, status, data, err, out)
}

// decode turns what Request returned into JSON's result.
func decode(path string, status int, data []byte, err error, out any) error {
	if err != nil {
		return err
	}
	if status == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	if status < 200 || status > 299 {
		msg, code := errorMessage(data)
		return &StatusError{Status: status, Message: msg, Code: code}
	}
	if out == nil || len(bytes.TrimSpace(data)) == 0 {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("unexpected response from %s: %w", path, err)
	}
	return nil
}

// errorMessage pulls a human-readable message and a code out of an error body, whichever shape
// it has: { error, code } from /api/cli/*, { message, code } from Better Auth, or OAuth's
// { error, error_description }.
func errorMessage(data []byte) (message, code string) {
	var body struct {
		Message          string `json:"message"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
		Code             string `json:"code"`
	}
	if json.Unmarshal(data, &body) != nil {
		return "", ""
	}
	switch {
	case body.ErrorDescription != "":
		return body.ErrorDescription, body.Code
	case body.Message != "":
		return body.Message, body.Code
	default:
		return body.Error, body.Code
	}
}
