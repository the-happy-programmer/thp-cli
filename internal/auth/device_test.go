package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/the-happy-programmer/thp-cli/internal/api"
)

func init() {
	second = time.Millisecond
	slowDownStep = 5 * time.Millisecond
}

// tokenServer answers each poll with the next response in turn.
func tokenServer(t *testing.T, responses ...func(w http.ResponseWriter)) (*api.Client, *atomic.Int32) {
	t.Helper()
	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != tokenPath || r.Method != http.MethodPost {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["grant_type"] != grantType || body["device_code"] != "secret" || body["client_id"] != ClientID {
			t.Errorf("bad token request body: %v", body)
		}
		n := int(polls.Add(1)) - 1
		if n >= len(responses) {
			n = len(responses) - 1
		}
		responses[n](w)
	}))
	t.Cleanup(srv.Close)
	return api.New(srv.URL, "test"), &polls
}

func oauthError(code string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
	}
}

func success(w http.ResponseWriter) {
	_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "tok", "token_type": "Bearer", "expires_in": 3600})
}

func code() *DeviceCode {
	return &DeviceCode{DeviceCode: "secret", UserCode: "WDJBMJHT", Interval: 1, ExpiresIn: 600}
}

func TestPollTokenWaitsThenSucceeds(t *testing.T) {
	client, polls := tokenServer(t,
		oauthError("authorization_pending"),
		oauthError("slow_down"),
		oauthError("authorization_pending"),
		success,
	)
	token, err := PollToken(context.Background(), client, code())
	if err != nil {
		t.Fatal(err)
	}
	if token.AccessToken != "tok" {
		t.Errorf("token = %q", token.AccessToken)
	}
	if polls.Load() != 4 {
		t.Errorf("polled %d times, want 4", polls.Load())
	}
}

func TestPollTokenOutcomes(t *testing.T) {
	cases := map[string]error{
		"access_denied": ErrDenied,
		"expired_token": ErrExpired,
		"invalid_grant": ErrExpired,
	}
	for code_, want := range cases {
		t.Run(code_, func(t *testing.T) {
			client, _ := tokenServer(t, oauthError(code_))
			_, err := PollToken(context.Background(), client, code())
			if !errors.Is(err, want) {
				t.Errorf("err = %v, want %v", err, want)
			}
		})
	}
}

func TestPollTokenExpiresLocally(t *testing.T) {
	client, _ := tokenServer(t, oauthError("authorization_pending"))
	c := code()
	c.ExpiresIn = 20 // 20ms with the test clock
	_, err := PollToken(context.Background(), client, c)
	if !errors.Is(err, ErrExpired) {
		t.Errorf("err = %v, want ErrExpired", err)
	}
}

func TestPollTokenGivesUpOnRepeatedServerErrors(t *testing.T) {
	client, polls := tokenServer(t, func(w http.ResponseWriter) { w.WriteHeader(http.StatusBadGateway) })
	_, err := PollToken(context.Background(), client, code())
	var se *api.StatusError
	if !errors.As(err, &se) || se.Status != http.StatusBadGateway {
		t.Errorf("err = %v, want 502 StatusError", err)
	}
	if polls.Load() != maxTransientFailures {
		t.Errorf("polled %d times, want %d", polls.Load(), maxTransientFailures)
	}
}

func TestDisplayCode(t *testing.T) {
	if got := (&DeviceCode{UserCode: "WDJBMJHT"}).DisplayCode(); got != "WDJB-MJHT" {
		t.Errorf("DisplayCode = %q", got)
	}
	if got := (&DeviceCode{UserCode: "ABC"}).DisplayCode(); got != "ABC" {
		t.Errorf("odd-length DisplayCode = %q", got)
	}
}
