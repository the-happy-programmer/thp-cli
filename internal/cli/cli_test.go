package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/the-happy-programmer/thp-cli/internal/api"
	"github.com/the-happy-programmer/thp-cli/internal/config"
	"github.com/the-happy-programmer/thp-cli/internal/credentials"
	"github.com/the-happy-programmer/thp-cli/internal/workspace"
)

type noKeyring struct{}

func (noKeyring) Set(string, string, string) error   { return http.ErrNotSupported }
func (noKeyring) Get(string, string) (string, error) { return "", http.ErrNotSupported }
func (noKeyring) Delete(string, string) error        { return http.ErrNotSupported }

const token = "session-token"

// site is a stand-in for thehappyprogrammer.com, shaped like docs/api.md.
type site struct {
	*httptest.Server
	mu         sync.Mutex
	loggedOut  int
	userAgent  string
	lastQuery  map[string]string
	lastCode   string
	hintsShown []string
	solved     bool
	// submitKeys is the Idempotency-Key of every submit, in order.
	submitKeys []string
	// dailySolved and dailyLangs shape GET /api/cli/daily.
	dailySolved bool
	dailyLangs  []string
}

func problem(slug string) api.Problem {
	return api.Problem{
		ProblemSummary: api.ProblemSummary{Slug: slug, Kind: "algo", Title: "Two Sum", Difficulty: "easy", Category: "Arrays", Status: "todo", XP: 10},
		URL:            "https://example.test/algorithms/" + slug,
		Description:    "Find two numbers that add up to target.",
		Language:       "go",
		StarterCode:    "package main\n\nfunc twoSum(nums []int, target int) []int {\n}\n",
		SampleTests:    []api.SampleTest{{ID: 1, Input: "nums = [2,7]\ntarget = 9", ExpectedOutput: "[0,1]"}},
		HintCount:      2,
	}
}

func newSite(t *testing.T) *site {
	t.Helper()
	s := &site{}
	authed := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			s.mu.Lock()
			s.userAgent = r.UserAgent()
			s.mu.Unlock()
			if r.Header.Get("Authorization") != "Bearer "+token {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"Session expired"}`))
				return
			}
			h(w, r)
		}
	}
	reply := func(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }
	query := func(r *http.Request) {
		q := map[string]string{}
		for k, v := range r.URL.Query() {
			q[k] = v[0]
		}
		s.mu.Lock()
		s.lastQuery = q
		s.mu.Unlock()
	}
	withProgress := func(p api.Problem) api.Problem {
		s.mu.Lock()
		defer s.mu.Unlock()
		p.HintsRevealed = append([]string{}, s.hintsShown...)
		p.XP = []int{10, 5, 2}[len(s.hintsShown)]
		p.XPAfterNextHint = []int{5, 2, 2}[len(s.hintsShown)]
		return p
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/auth/device/code", func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]any{
			"device_code": "secret-device-code", "user_code": "WDJBMJHT",
			"verification_uri": "https://example.test/device", "verification_uri_complete": "https://example.test/device?user_code=WDJBMJHT",
			"expires_in": 600, "interval": 1,
		})
	})
	mux.HandleFunc("POST /api/auth/device/token", func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]any{"access_token": token, "token_type": "Bearer"})
	})
	mux.HandleFunc("GET /api/cli/me", authed(func(w http.ResponseWriter, r *http.Request) {
		reply(w, map[string]any{"name": "Ada", "username": "ada", "email": "ada@example.test", "isPro": true})
	}))
	mux.HandleFunc("POST /api/cli/logout", authed(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.loggedOut++
		s.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET /api/cli/problems", authed(func(w http.ResponseWriter, r *http.Request) {
		query(r)
		reply(w, map[string]any{"problems": []api.ProblemSummary{problem("two-sum").ProblemSummary}, "nextCursor": nil})
	}))
	mux.HandleFunc("GET /api/cli/problems/next", authed(func(w http.ResponseWriter, r *http.Request) {
		query(r)
		p := withProgress(problem("two-sum"))
		if r.URL.Query().Get("difficulty") == "hard" {
			reply(w, map[string]any{"problem": nil})
			return
		}
		switch r.URL.Query().Get("status") {
		case "attempted":
			p.Status = "attempted"
			p.LastAttempt = &api.Attempt{Code: "// my earlier try\n", Passed: 3, Total: 5, CreatedAt: time.Now().Add(-50 * time.Hour).UTC().Format(time.RFC3339)}
		case "solved":
			p.Status, p.XP = "solved", 0
		}
		reply(w, map[string]any{"problem": p})
	}))
	mux.HandleFunc("GET /api/cli/problems/{slug}", authed(func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("slug") == "pro-only" {
			w.WriteHeader(http.StatusForbidden)
			reply(w, map[string]string{"error": "Needs Pro", "code": "pro_required"})
			return
		}
		reply(w, withProgress(problem(r.PathValue("slug"))))
	}))
	mux.HandleFunc("POST /api/cli/problems/{slug}/run", authed(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Language, Code string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.mu.Lock()
		s.lastCode = body.Code
		s.mu.Unlock()
		reply(w, api.RunResult{Status: "wrong_answer", Passed: 0, Total: 1, Results: []api.TestResult{
			{Passed: false, Input: "nums = [2,7]\ntarget = 9", ExpectedOutput: "[0,1]", Output: "[]"},
		}})
	}))
	mux.HandleFunc("POST /api/cli/problems/{slug}/submit", authed(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.submitKeys = append(s.submitKeys, r.Header.Get("Idempotency-Key"))
		first := !s.solved
		s.solved = true
		s.mu.Unlock()
		xp := 0
		if first {
			xp = 10
		}
		ms := 4
		reply(w, api.SubmitResult{
			Result:    api.RunResult{Status: "accepted", Passed: 12, Total: 12, Runtime: &ms},
			XPAwarded: xp, FirstSolve: first,
		})
	}))
	mux.HandleFunc("POST /api/cli/problems/{slug}/hints", authed(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Index int }
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.mu.Lock()
		defer s.mu.Unlock()
		if body.Index != len(s.hintsShown) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		h := []string{"Use a map.", "Store the complement."}[body.Index]
		s.hintsShown = append(s.hintsShown, h)
		reply(w, api.HintResult{Index: body.Index, Hint: h, XP: []int{10, 5, 2}[len(s.hintsShown)]})
	}))
	mux.HandleFunc("GET /api/cli/daily", authed(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		solved, langs := s.dailySolved, s.dailyLangs
		s.mu.Unlock()
		if langs == nil {
			langs = []string{"go", "python"}
		}
		d := api.Daily{Solved: solved, Streak: 4, Title: "Valid Anagram", Languages: langs}
		for _, l := range langs {
			if l == r.URL.Query().Get("lang") {
				p := withProgress(problem("valid-anagram"))
				p.Title, p.IsDaily = "Valid Anagram", true
				d.Problem = &p
			}
		}
		reply(w, d)
	}))
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

func (s *site) host() string { return strings.TrimPrefix(s.URL, "http://") }

// newApp is a CLI with its own config folder, already logged in to s.
func newApp(t *testing.T, s *site) *app {
	t.Helper()
	dir := t.TempDir()
	a := &app{
		store: &credentials.Store{Keyring: noKeyring{}, Path: filepath.Join(dir, "credentials")},
		files: config.Files{Dir: dir},
		in:    strings.NewReader(""),
	}
	if _, err := a.store.Save(s.host(), token); err != nil {
		t.Fatal(err)
	}
	return a
}

func run(t *testing.T, a *app, s *site, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	a.out, a.errOut = &out, &out
	root := newRootCmd(a)
	root.SetArgs(append(args, "--api-url="+s.URL))
	err := root.ExecuteContext(context.Background())
	return out.String(), err
}

func mustContain(t *testing.T, out string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(out, w) {
			t.Errorf("output missing %q:\n%s", w, out)
		}
	}
}

func TestLoginWhoamiLogout(t *testing.T) {
	s := newSite(t)
	a := newApp(t, s)
	_ = a.store.Delete(s.host())
	var opened string
	openBrowser = func(url string) error { opened = url; return nil }

	out, err := run(t, a, s, "login")
	if err != nil {
		t.Fatalf("login: %v\n%s", err, out)
	}
	mustContain(t, out, "! Your code: WDJB-MJHT", "Opening https://example.test/device", "✓ Logged in as Ada (ada@example.test)")
	if strings.Contains(out, "secret-device-code") {
		t.Error("login printed the device code secret")
	}
	if opened != "https://example.test/device?user_code=WDJBMJHT" {
		t.Errorf("opened %q", opened)
	}
	if !strings.HasPrefix(s.userAgent, "thp-cli/dev (") {
		t.Errorf("User-Agent = %q", s.userAgent)
	}

	out, err = run(t, a, s, "whoami")
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, out, "as Ada (ada@example.test) · Pro")

	out, err = run(t, a, s, "logout")
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, out, "✓ Logged out")
	if s.loggedOut != 1 {
		t.Errorf("logout calls = %d", s.loggedOut)
	}
	if _, err := run(t, a, s, "whoami"); err != errNotLoggedIn {
		t.Errorf("whoami after logout: err = %v", err)
	}
}

func TestExpiredSessionSaysToLogIn(t *testing.T) {
	s := newSite(t)
	a := newApp(t, s)
	_, _ = a.store.Save(s.host(), "revoked-token")
	for _, cmd := range []string{"whoami", "problems"} {
		if _, err := run(t, a, s, cmd); err != errSessionExpired {
			t.Errorf("%s with a revoked token: err = %v", cmd, err)
		}
	}
}

func TestNextSetsUpAFolder(t *testing.T) {
	s := newSite(t)
	a := newApp(t, s)
	dir := t.TempDir()

	out, err := run(t, a, s, "next", "--easy", "--lang", "golang", "--dir", dir)
	if err != nil {
		t.Fatalf("next: %v\n%s", err, out)
	}
	mustContain(t, out, "✓ Two Sum · Easy · +10 XP", "solution.go", "your starting code", "thp test")
	if q := s.lastQuery; q["lang"] != "go" || q["difficulty"] != "easy" || q["status"] != "todo" || q["kind"] != "algo" {
		t.Errorf("next query = %v", q)
	}

	folder, err := workspace.Find(filepath.Join(dir, "two-sum"))
	if err != nil {
		t.Fatal(err)
	}
	if folder.Meta.Slug != "two-sum" || folder.Meta.Language != "go" || folder.Meta.Host != s.host() {
		t.Errorf("meta = %+v", folder.Meta)
	}
	code, _ := folder.ReadSolution()
	if !strings.Contains(code, "func twoSum") {
		t.Errorf("solution = %q", code)
	}
	readme, _ := os.ReadFile(filepath.Join(folder.Dir, "README.md"))
	mustContain(t, string(readme), "# Two Sum", "Find two numbers", "Example 1", "[0,1]")

	// A second next excludes what it just gave, and won't overwrite the folder.
	_, err = run(t, a, s, "next", "--easy", "--lang", "go", "--dir", dir)
	if s.lastQuery["exclude"] != "two-sum" {
		t.Errorf("second next exclude = %q", s.lastQuery["exclude"])
	}
	var exists *workspace.ErrExists
	if !errors.As(err, &exists) {
		t.Errorf("second next into the same folder: err = %v", err)
	}
}

func TestNextRetryAndRedo(t *testing.T) {
	s := newSite(t)

	// No terminal: keep the earlier attempt.
	a := newApp(t, s)
	dir := t.TempDir()
	if out, err := run(t, a, s, "next", "--retry", "-l", "go", "--dir", dir); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	code, _ := os.ReadFile(filepath.Join(dir, "two-sum", "solution.go"))
	if !strings.Contains(string(code), "my earlier try") {
		t.Errorf("retry without a terminal didn't keep the last attempt: %q", code)
	}

	// At a terminal, answering "fresh" gives the starter code.
	a = newApp(t, s)
	a.interactive, a.in = true, strings.NewReader("fresh\n")
	dir = t.TempDir()
	out, err := run(t, a, s, "next", "--retry", "-l", "go", "--dir", dir)
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, out, "tried 2 days ago", "3/5 tests passed")
	code, _ = os.ReadFile(filepath.Join(dir, "two-sum", "solution.go"))
	if !strings.Contains(string(code), "func twoSum") {
		t.Errorf("fresh retry: %q", code)
	}

	// A redo says there's no XP.
	out, err = run(t, a, s, "next", "--redo", "-l", "go", "--dir", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, out, "solved before, no XP")

	// Nothing hard left.
	_, err = run(t, a, s, "next", "--hard", "-l", "go", "--dir", t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "No new hard Go algos left") {
		t.Errorf("no match: err = %v", err)
	}
}

func TestTestSubmitHint(t *testing.T) {
	s := newSite(t)
	a := newApp(t, s)
	dir := t.TempDir()
	if _, err := run(t, a, s, "pull", "two-sum", "-l", "go", "--dir", dir); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(dir, "two-sum")
	if err := os.WriteFile(filepath.Join(folder, "solution.go"), []byte("// my answer\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, a, s, "test", folder)
	if !errors.Is(err, errFailed) {
		t.Errorf("failing test: err = %v", err)
	}
	mustContain(t, out, "✗ Example 1", "expected  [0,1]", "got       []", "Wrong answer · 0/1")
	if s.lastCode != "// my answer\n" {
		t.Errorf("sent code %q", s.lastCode)
	}

	out, err = run(t, a, s, "submit", folder)
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, out, "✓ Accepted · 12/12 tests · 4 ms · +10 XP")
	out, _ = run(t, a, s, "submit", folder)
	mustContain(t, out, "Solved again")
	if len(s.submitKeys) != 2 || len(s.submitKeys[0]) != 36 || s.submitKeys[0] == s.submitKeys[1] {
		t.Errorf("each submit needs its own Idempotency-Key, got %q", s.submitKeys)
	}

	// No terminal and no --yes: refuse rather than spend XP silently.
	if _, err := run(t, a, s, "hint", folder); err == nil || !strings.Contains(err.Error(), "from 10 to 5") {
		t.Errorf("hint without --yes: err = %v", err)
	}
	out, err = run(t, a, s, "hint", "--yes", folder)
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, out, "Hint 1 of 2", "Use a map.")
	readme, _ := os.ReadFile(filepath.Join(folder, "README.md"))
	mustContain(t, string(readme), "Hints you've opened", "Use a map.")

	out, _ = run(t, a, s, "hint", "-y", folder)
	mustContain(t, out, "Use a map.", "Hint 2 of 2", "Store the complement.")
}

func TestProRequiredAndConfig(t *testing.T) {
	s := newSite(t)
	a := newApp(t, s)

	_, err := run(t, a, s, "pull", "pro-only", "-l", "go", "--dir", t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "needs Pro: "+s.URL+"/pricing") {
		t.Errorf("pro: err = %v", err)
	}

	if _, err := run(t, a, s, "next"); err == nil || !strings.Contains(err.Error(), "thp config set lang") {
		t.Errorf("next without a language: err = %v", err)
	}
	out, err := run(t, a, s, "config", "set", "lang", "ts")
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, out, "lang = typescript")
	if _, err := run(t, a, s, "config", "set", "lang", "cobol"); err == nil {
		t.Error("accepted an unknown language")
	}
	_, _ = run(t, a, s, "next", "--dir", t.TempDir())
	if s.lastQuery["lang"] != "typescript" {
		t.Errorf("next used lang %q, want the configured typescript", s.lastQuery["lang"])
	}
}

func TestDaily(t *testing.T) {
	s := newSite(t)
	a := newApp(t, s)
	dir := t.TempDir()

	out, err := run(t, a, s, "daily", "-l", "go", "--dir", dir)
	if err != nil {
		t.Fatalf("daily: %v\n%s", err, out)
	}
	mustContain(t, out, "★ Daily challenge: Valid Anagram · Easy · +10 XP", "valid-anagram", "make your streak 5 days")
	if _, err := workspace.Find(filepath.Join(dir, "valid-anagram")); err != nil {
		t.Fatal(err)
	}

	// Running it again points at the folder instead of failing.
	out, err = run(t, a, s, "today", "-l", "go", "--dir", dir)
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, out, "is already in", "valid-anagram")

	// Not in this language: say which ones it is in.
	_, err = run(t, a, s, "daily", "-l", "rust", "--dir", t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "isn't available in Rust. It is in go, python: try --lang go") {
		t.Errorf("daily in rust: err = %v", err)
	}

	// Solved: say so, and create nothing.
	s.dailySolved = true
	empty := t.TempDir()
	out, err = run(t, a, s, "daily", "-l", "go", "--dir", empty)
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, out, "You've solved today's daily, Valid Anagram. Streak: 4 days.", "The next one is in")
	if entries, _ := os.ReadDir(empty); len(entries) != 0 {
		t.Error("daily created a folder after it was solved")
	}
}
