package api

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// The /api/cli/* endpoints. Shapes are documented in docs/api.md.

// ProblemSummary is one row of the problem list.
type ProblemSummary struct {
	Slug       string   `json:"slug"`
	Kind       string   `json:"kind"`
	Title      string   `json:"title"`
	Difficulty string   `json:"difficulty"`
	Category   string   `json:"category"`
	Tags       []string `json:"tags"`
	IsFree     bool     `json:"isFree"`
	Locked     bool     `json:"locked"`
	Status     string   `json:"status"`
	XP         int      `json:"xp"`
	// IsDaily marks today's daily challenge (for this user's plan).
	IsDaily bool `json:"isDaily"`
}

// SampleTest is a visible test case.
type SampleTest struct {
	ID             int    `json:"id"`
	Input          string `json:"input"`
	ExpectedOutput string `json:"expectedOutput"`
	Explanation    string `json:"explanation,omitempty"`
}

// Attempt is the user's latest submission in the requested language.
type Attempt struct {
	Code      string `json:"code"`
	Passed    int    `json:"passed"`
	Total     int    `json:"total"`
	CreatedAt string `json:"createdAt"`
}

// Problem is everything needed to work on a problem locally.
type Problem struct {
	ProblemSummary
	URL             string       `json:"url"`
	Description     string       `json:"description"`
	Language        string       `json:"language"`
	StarterCode     string       `json:"starterCode"`
	SampleTests     []SampleTest `json:"sampleTests"`
	HintCount       int          `json:"hintCount"`
	HintsRevealed   []string     `json:"hintsRevealed"`
	XPAfterNextHint int          `json:"xpAfterNextHint"`
	LastAttempt     *Attempt     `json:"lastAttempt"`
}

// TestResult mirrors the website's TestResult.
type TestResult struct {
	Passed         bool   `json:"passed"`
	Input          string `json:"input,omitempty"`
	ExpectedOutput string `json:"expectedOutput,omitempty"`
	Output         string `json:"output,omitempty"`
	Stdout         string `json:"stdout,omitempty"`
	Error          string `json:"error,omitempty"`
}

// RunResult mirrors the website's RunResult.
type RunResult struct {
	Status  string       `json:"status"`
	Runtime *int         `json:"runtime"`
	Passed  int          `json:"passed"`
	Total   int          `json:"total"`
	Results []TestResult `json:"results"`
	Error   string       `json:"error,omitempty"`
	Stdout  string       `json:"stdout,omitempty"`
	Stderr  string       `json:"stderr,omitempty"`
}

// SubmitResult is a judged submit.
type SubmitResult struct {
	Result     RunResult `json:"result"`
	XPAwarded  int       `json:"xpAwarded"`
	FirstSolve bool      `json:"firstSolve"`
	RankUp     *struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	} `json:"rankUp"`
}

// HintResult is a newly revealed hint.
type HintResult struct {
	Index int    `json:"index"`
	Hint  string `json:"hint"`
	XP    int    `json:"xp"`
}

// Filter narrows the list and the random pick. Empty fields are left out.
type Filter struct {
	Kind       string
	Difficulty string
	Status     string
	Topic      string
	Language   string
	Exclude    []string
}

func (f Filter) query() url.Values {
	q := url.Values{}
	set := func(k, v string) {
		if v != "" {
			q.Set(k, v)
		}
	}
	set("kind", f.Kind)
	set("difficulty", f.Difficulty)
	set("status", f.Status)
	set("topic", f.Topic)
	set("lang", f.Language)
	if len(f.Exclude) > 0 {
		q.Set("exclude", strings.Join(f.Exclude, ","))
	}
	return q
}

func withQuery(path string, q url.Values) string {
	if len(q) == 0 {
		return path
	}
	return path + "?" + q.Encode()
}

// ListProblems returns one page; pass the returned cursor to get the next ("" when done).
func (c *Client) ListProblems(ctx context.Context, f Filter, cursor string) ([]ProblemSummary, string, error) {
	q := f.query()
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	var page struct {
		Problems   []ProblemSummary `json:"problems"`
		NextCursor *string          `json:"nextCursor"`
	}
	if err := c.JSON(ctx, http.MethodGet, withQuery("/api/cli/problems", q), nil, &page); err != nil {
		return nil, "", err
	}
	next := ""
	if page.NextCursor != nil {
		next = *page.NextCursor
	}
	return page.Problems, next, nil
}

// ErrNoMatch means no problem fits the filter.
var ErrNoMatch = errors.New("no problem matches")

// NextProblem picks a random problem matching f. f.Language is required.
func (c *Client) NextProblem(ctx context.Context, f Filter) (*Problem, error) {
	var res struct {
		Problem *Problem `json:"problem"`
	}
	if err := c.JSON(ctx, http.MethodGet, withQuery("/api/cli/problems/next", f.query()), nil, &res); err != nil {
		return nil, err
	}
	if res.Problem == nil {
		return nil, ErrNoMatch
	}
	return res.Problem, nil
}

func problemPath(slug string) string {
	return "/api/cli/problems/" + url.PathEscape(slug)
}

// GetProblem returns one problem with its starter code in lang.
func (c *Client) GetProblem(ctx context.Context, slug, lang string) (*Problem, error) {
	var p Problem
	q := url.Values{"lang": {lang}}
	if err := c.JSON(ctx, http.MethodGet, withQuery(problemPath(slug), q), nil, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

type codeBody struct {
	Language string `json:"language"`
	Code     string `json:"code"`
}

// Run checks code against the sample tests. Nothing is recorded.
func (c *Client) Run(ctx context.Context, slug, lang, code string) (*RunResult, error) {
	var r RunResult
	if err := c.JSON(ctx, http.MethodPost, problemPath(slug)+"/run", codeBody{lang, code}, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// submitAttempts is how many times Submit sends one submit before giving up. The waits between
// them are 1, 2 and 4 seconds.
const submitAttempts = 4

// second is a test seam: tests shorten the waits between submit attempts.
var second = time.Second

// Submit judges code against every test and records the submission. It sends an
// Idempotency-Key made for this call, and retries with the same key when the answer got lost
// (network error, timeout, 502, 504) or the first attempt is still being judged (409): the
// site then replays the first answer instead of recording a second submission.
func (c *Client) Submit(ctx context.Context, slug, lang, code string) (*SubmitResult, error) {
	path := problemPath(slug) + "/submit"
	header := http.Header{}
	header.Set("Idempotency-Key", newIdempotencyKey())
	wait := second
	for attempt := 1; ; attempt++ {
		status, data, err := c.request(ctx, http.MethodPost, path, header, codeBody{lang, code})
		if attempt < submitAttempts && ctx.Err() == nil && retryable(status, err) {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(wait):
			}
			wait *= 2
			continue
		}
		var r SubmitResult
		if err := decode(path, status, data, err, &r); err != nil {
			return nil, err
		}
		return &r, nil
	}
}

// retryable says whether a submit attempt may be sent again with the same Idempotency-Key.
func retryable(status int, err error) bool {
	if err != nil {
		return true
	}
	switch status {
	case http.StatusConflict, http.StatusBadGateway, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// newIdempotencyKey returns a random UUID v4.
func newIdempotencyKey() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // Never fails: crypto/rand crashes the program instead.
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// RevealHint opens hint number index (0-based). It lowers the XP an unsolved problem pays.
func (c *Client) RevealHint(ctx context.Context, slug string, index int) (*HintResult, error) {
	var r HintResult
	body := map[string]int{"index": index}
	if err := c.JSON(ctx, http.MethodPost, problemPath(slug)+"/hints", body, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// Daily is today's daily challenge for this user's plan.
type Daily struct {
	Solved    bool     `json:"solved"` // solved today
	Streak    int      `json:"streak"`
	Title     string   `json:"title"`
	Languages []string `json:"languages"`
	// Problem is nil when the daily has no starter code in the language asked for.
	Problem *Problem `json:"problem"`
}

// GetDaily returns today's daily challenge, with its starter code in lang.
func (c *Client) GetDaily(ctx context.Context, lang string) (*Daily, error) {
	var d Daily
	q := url.Values{"lang": {lang}}
	if err := c.JSON(ctx, http.MethodGet, withQuery("/api/cli/daily", q), nil, &d); err != nil {
		return nil, err
	}
	return &d, nil
}
