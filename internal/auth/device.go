// Package auth implements the OAuth 2.0 device authorization grant (RFC 8628) against
// Better Auth's device-authorization plugin on thehappyprogrammer.com.
package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/the-happy-programmer/thp-cli/internal/api"
)

const (
	// ClientID identifies the CLI to the server.
	ClientID = "thp-cli"

	codePath  = "/api/auth/device/code"
	tokenPath = "/api/auth/device/token"
	grantType = "urn:ietf:params:oauth:grant-type:device_code"

	// How many polls in a row may fail (network error or 5xx) before giving up.
	maxTransientFailures = 3
)

// Swapped out in tests so polling doesn't take real seconds.
var (
	second       = time.Second
	slowDownStep = 5 * time.Second
)

var (
	// ErrDenied means the person pressed Deny on the website.
	ErrDenied = errors.New("Login cancelled")
	// ErrExpired means the code ran out before it was approved.
	ErrExpired = errors.New("Code expired, run thp login again")
)

// DeviceCode is the server's answer to a code request. DeviceCode is a secret: never print it.
type DeviceCode struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int    `json:"expires_in"`
	Interval                int    `json:"interval"`
}

// DisplayCode is the user code split in two halves for reading off a terminal: WDJB-MJHT.
func (d *DeviceCode) DisplayCode() string {
	if len(d.UserCode) < 2 || len(d.UserCode)%2 != 0 {
		return d.UserCode
	}
	half := len(d.UserCode) / 2
	return d.UserCode[:half] + "-" + d.UserCode[half:]
}

// BrowserURL is the page to open: the one with the code filled in, if the server gave it.
func (d *DeviceCode) BrowserURL() string {
	if d.VerificationURIComplete != "" {
		return d.VerificationURIComplete
	}
	return d.VerificationURI
}

// Token is what the CLI gets once the person approves.
type Token struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
}

type tokenError struct {
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

// RequestCode starts a login: step 1 of the flow.
func RequestCode(ctx context.Context, client *api.Client) (*DeviceCode, error) {
	var code DeviceCode
	err := client.JSON(ctx, http.MethodPost, codePath, map[string]string{"client_id": ClientID}, &code)
	if err != nil {
		return nil, fmt.Errorf("couldn't start login: %w", err)
	}
	if code.DeviceCode == "" || code.UserCode == "" || code.BrowserURL() == "" {
		return nil, errors.New("couldn't start login: the server's answer was missing fields")
	}
	return &code, nil
}

// PollToken waits for the person to approve the code on the website: step 3 of the flow.
// It returns ErrDenied, ErrExpired, ctx.Err() (e.g. Ctrl-C) or another error.
func PollToken(ctx context.Context, client *api.Client, code *DeviceCode) (*Token, error) {
	interval := time.Duration(code.Interval) * second
	if interval <= 0 {
		interval = 5 * second // RFC 8628's default.
	}
	if code.ExpiresIn > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(code.ExpiresIn)*second)
		defer cancel()
	}

	body := map[string]string{
		"grant_type":  grantType,
		"device_code": code.DeviceCode,
		"client_id":   ClientID,
	}
	failures := 0

	for {
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, expiredOr(ctx.Err())
		case <-timer.C:
		}

		status, data, err := client.Request(ctx, http.MethodPost, tokenPath, body)
		if err != nil {
			if ctx.Err() != nil {
				return nil, expiredOr(ctx.Err())
			}
			if failures++; failures >= maxTransientFailures {
				return nil, err
			}
			continue
		}

		if status == http.StatusOK {
			var token Token
			if err := json.Unmarshal(data, &token); err != nil || token.AccessToken == "" {
				return nil, errors.New("the server approved the login but sent no token")
			}
			return &token, nil
		}

		var e tokenError
		if json.Unmarshal(data, &e) != nil || e.Error == "" {
			if status >= 500 {
				if failures++; failures >= maxTransientFailures {
					return nil, &api.StatusError{Status: status}
				}
				continue
			}
			return nil, &api.StatusError{Status: status}
		}
		failures = 0

		switch e.Error {
		case "authorization_pending":
			// Not approved yet: wait and poll again.
		case "slow_down":
			interval += slowDownStep
		case "access_denied":
			return nil, ErrDenied
		case "expired_token", "invalid_grant":
			// The plugin answers invalid_grant once an expired code has been cleaned up.
			return nil, ErrExpired
		default:
			msg := e.ErrorDescription
			if msg == "" {
				msg = e.Error
			}
			return nil, fmt.Errorf("login failed: %s", msg)
		}
	}
}

func expiredOr(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return ErrExpired
	}
	return err
}
