# thp CLI

Go CLI (Cobra) for thehappyprogrammer.com: device-flow login, then fetch, test and submit problems
from the terminal. Public, MIT-licensed, distributed through Homebrew. User docs: `README.md`.
API contract with the website: `docs/api.md`.

## Hard rules

- **Never commit, push, tag, release or open PRs.** Leave every change uncommitted in the working
  tree; the maintainer reviews and commits. This includes `git commit --amend`, `git stash`,
  rebases, and anything that rewrites history or touches the remote.
- **Never print or log secrets:** the access token, the OAuth `device_code`, keychain contents.
  The user code (`WDJB-MJHT`) is the only part of a login that may be shown.
- **Never weaken credential storage.** Tokens go to the OS keychain; the file fallback is written
  `0600` atomically (temp file + rename). No tokens in env vars, flags, config files or logs.
- **Keep `docs/api.md` the source of truth.** A change to a request or response shape lands in
  `docs/api.md`, `internal/api` and the fake site in `internal/cli/cli_test.go` together. The
  website implements the same document: flag any change to the maintainer.
- **Keep the User-Agent `thp-cli/<version> (<GOOS>)`.** The site labels CLI sessions by it.

## Commands

```sh
make test    # go test, normal and -tags dev builds
make lint    # gofmt, go vet (both builds), staticcheck, govulncheck: CI runs exactly this
make dev     # ./thp against http://localhost:3000
```

Run `make test lint` and `go mod tidy -diff` before calling work done. CI (`.github/workflows/ci.yml`)
also runs the tests with `-race` and on macOS and Windows.

## Layout

| Package | Owns |
|---|---|
| `cmd/thp` | `main`: calls `cli.Execute`, nothing else |
| `internal/cli` | Cobra commands, flags, prompts, all terminal output |
| `internal/api` | HTTP client, endpoint methods, response types, default site per build tag |
| `internal/auth` | RFC 8628 device flow |
| `internal/credentials` | Keychain with the `0600` file fallback |
| `internal/config` | Config folder, settings, state (`recent` picks) |
| `internal/workspace` | Problem folders, `.thp.json`, languages, Go package-clause handling |

Dependencies point down the table, never up: only `internal/cli` imports Cobra or writes to the
terminal. Everything is `internal/`: there's no public Go API to keep stable.

## Code rules

- **DRY.** Before writing a helper, check `internal/cli/helpers.go` and the package that owns the
  concern. One definition per concept: languages live in `workspace.Languages`, statuses in
  `statusLabels`, settings keys in `config.Keys`.
- **No dead code.** Delete unused functions, fields, flags, parameters and commented-out code in
  the same change that orphans them. Response structs carry only fields the CLI reads. Check with
  `go run golang.org/x/tools/cmd/deadcode@latest -test ./...`.
- **Standard library first.** Adding a module needs a clear reason; prefer a few lines of code
  over a dependency. Current set: cobra, go-keyring, pkg/browser, x/term.
- **Context everywhere.** Every network call takes `cmd.Context()`, which Ctrl-C cancels. No
  `context.Background()` outside `Execute` and tests.
- **No globals** except build-time values (`Version`, `DefaultBaseURL`) and test seams
  (`openBrowser`, `auth.second`). Commands get what they need from the `app` struct.
- **Cross-platform.** `filepath`, never hard-coded `/`. No shelling out except the browser
  opener and the user's configured editor. Code must build for darwin, linux and windows.
- **Errors.**
  - Wrap internal errors with `%w` and context (`fmt.Errorf("reading stored credentials: %w", err)`).
  - Errors a command returns are shown to people as is: write them as plain sentences that say
    what to do next (`You're not logged in. Run thp login.`). That's why `staticcheck.conf`
    disables ST1005.
  - Map API errors through `app.friendly`. Never `panic`; only `main` calls `os.Exit`, with the code `Execute` returns.
  - A command that already printed its failure returns `errFailed`, so the exit code is 1
    without a second message.
- **Output.**
  - Write through `cmd.OutOrStdout()` and `a.errOut`, never `fmt.Println` directly, so tests can
    capture it.
  - Markers: `✓` done, `✗` failed, `!` needs attention, `★` daily challenge. Two-space indent
    under a marker line.
  - Prompt only when `a.interactive`. Without a terminal, choose the safe default or refuse with
    the flag to pass (`--yes`).
- **Copy.** Short, plain, friendly. Match the website's words (Approve, Pro, XP, daily challenge,
  bug hunt). No jargon in user-facing text.

## Tests

- No network and no real keychain: the fake site (`newSite`) in `internal/cli/cli_test.go`, and
  fake `Keyring` implementations. `t.TempDir()` for every file and config folder.
- Every new command or flag gets a test through `run(t, a, s, args...)` asserting on its output
  and on what reached the fake server.
- Speed up time through package seams (`auth.second`, `slowDownStep`), never real sleeps.
- Test both builds: anything touching `DefaultBaseURL` or `DevBuild` must pass `-tags dev`.

## Gotchas

- Go starter code has no `package` clause. `workspace.AddGoPackage` writes one locally and
  `StripGoPackage` blanks it (not deletes it) before sending, so the judge's line numbers match
  the file. Don't change that to deleting the line.
- The token works only on `/api/cli/*`. Never call Better Auth routes with it; the account
  endpoints are `/api/cli/me` and `/api/cli/logout`.
- `--api-url` is a hidden flag for development; documented configuration is `THP_API_URL`.
- Release config is `.goreleaser.yaml`; check it with `goreleaser check`. Workflow actions are
  pinned to commit SHAs: keep them pinned when updating.
