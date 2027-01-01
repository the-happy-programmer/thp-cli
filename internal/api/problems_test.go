package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sync"
	"testing"
	"time"
)

var uuidV4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// submitSite answers each submit with the next of answers (the last one repeats) and records
// the Idempotency-Key it got. A 0 answer drops the connection, like a network failure.
func submitSite(t *testing.T, answers ...int) (*Client, func() []string) {
	t.Helper()
	second = time.Millisecond
	t.Cleanup(func() { second = time.Second })
	var mu sync.Mutex
	var keys []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		status := answers[min(len(keys), len(answers))-1]
		mu.Unlock()
		switch status {
		case 0:
			conn, _, _ := w.(http.Hijacker).Hijack()
			_ = conn.Close()
		case http.StatusOK:
			w.Header().Set("Idempotent-Replayed", "true")
			_ = json.NewEncoder(w).Encode(SubmitResult{Result: RunResult{Status: "accepted"}, XPAwarded: 10, FirstSolve: true})
		default:
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":"A request with this Idempotency-Key is still running"}`))
		}
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL, "thp-cli/test (linux)"), func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string{}, keys...)
	}
}

func TestSubmitRetriesWithTheSameKey(t *testing.T) {
	c, keys := submitSite(t, 0, http.StatusGatewayTimeout, http.StatusConflict, http.StatusOK)
	r, err := c.Submit(context.Background(), "two-sum", "go", "// code\n")
	if err != nil {
		t.Fatal(err)
	}
	if r.Result.Status != "accepted" || r.XPAwarded != 10 {
		t.Errorf("result = %+v", r)
	}
	got := keys()
	if len(got) != 4 || !uuidV4.MatchString(got[0]) {
		t.Fatalf("keys = %q", got)
	}
	for _, k := range got {
		if k != got[0] {
			t.Errorf("retries changed the key: %q", got)
		}
	}

	// A new submit gets a new key.
	if _, err := c.Submit(context.Background(), "two-sum", "go", "// code\n"); err != nil {
		t.Fatal(err)
	}
	if again := keys()[4]; again == got[0] {
		t.Errorf("second submit reused key %q", again)
	}
}

func TestSubmitGivesUp(t *testing.T) {
	c, keys := submitSite(t, http.StatusConflict)
	_, err := c.Submit(context.Background(), "two-sum", "go", "")
	var se *StatusError
	if !errors.As(err, &se) || se.Status != http.StatusConflict || se.Message != "A request with this Idempotency-Key is still running" {
		t.Errorf("err = %v", err)
	}
	if n := len(keys()); n != submitAttempts {
		t.Errorf("%d attempts, want %d", n, submitAttempts)
	}
}

func TestSubmitDoesNotRetryAnAnswer(t *testing.T) {
	for _, status := range []int{http.StatusUnprocessableEntity, http.StatusBadRequest, http.StatusServiceUnavailable, http.StatusTooManyRequests} {
		c, keys := submitSite(t, status)
		if _, err := c.Submit(context.Background(), "two-sum", "go", ""); err == nil {
			t.Errorf("%d: no error", status)
		}
		if n := len(keys()); n != 1 {
			t.Errorf("%d: %d attempts, want 1", status, n)
		}
	}
}

func TestSubmitStopsOnCancel(t *testing.T) {
	c, _ := submitSite(t, 0)
	second = time.Hour
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := c.Submit(ctx, "two-sum", "go", ""); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v", err)
	}
}
