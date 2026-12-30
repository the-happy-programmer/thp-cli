# thp

[![CI](https://github.com/the-happy-programmer/thp-cli/actions/workflows/ci.yml/badge.svg)](https://github.com/the-happy-programmer/thp-cli/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/the-happy-programmer/thp-cli)](https://github.com/the-happy-programmer/thp-cli/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

The official command-line tool for [The Happy Programmer](https://thehappyprogrammer.com).
Pick an algorithm challenge or a bug hunt, solve it in your own editor, and run it against the
site's judge without leaving the terminal.

```console
$ thp next --easy
✓ Two Sum · Easy · +10 XP
  Created ./two-sum/
    README.md      the problem
    solution.go    your starting code
  Next: cd ./two-sum && thp test

$ cd two-sum && thp test
Testing Two Sum in Go…
✓ Example 1
✓ Example 2
✓ Example 3

All 3 examples pass · 24 ms. Run thp submit to check every test.

$ thp submit
Submitting Two Sum in Go…
✓ Accepted · 12/12 tests · 4 ms · +10 XP
```

## Contents

- [Install](#install)
- [Getting started](#getting-started)
- [Commands](#commands)
- [Problem folders](#problem-folders)
- [Languages](#languages)
- [Configuration](#configuration)
- [Signing in and security](#signing-in-and-security)
- [Scripting](#scripting)
- [Troubleshooting](#troubleshooting)
- [Development](#development)
- [License](#license)

## Install

### Homebrew (macOS and Linux)

```sh
brew tap the-happy-programmer/tap
brew install thp
```

You only add the tap once; after that it's `brew upgrade thp` to update and `brew uninstall thp`
to remove it. To do both in one line: `brew install the-happy-programmer/tap/thp`.

### Download a binary

Every [release](https://github.com/the-happy-programmer/thp-cli/releases) has archives for
macOS, Linux and Windows on Intel and ARM, with a `checksums.txt` to verify them. Unpack
it and put `thp` somewhere on your `PATH`.

### With Go

```sh
go install github.com/the-happy-programmer/thp-cli/cmd/thp@latest
```

Check it works:

```sh
thp --version
```

## Getting started

1. **Sign in.** `thp login` shows a code and opens the site in your browser. Check that the code
   matches, then press **Approve**.

   ```console
   $ thp login
   ! Your code: WDJB-MJHT
     Opening https://thehappyprogrammer.com/device …
     Waiting for you to approve it in the browser (Ctrl-C to cancel)
   ✓ Logged in as Ada (ada@example.com)
   ```

2. **Pick your language** once, so you don't have to pass `--lang` every time:

   ```sh
   thp config set lang go
   ```

3. **Get a problem.** `thp next` picks one you haven't tried. `thp daily` gets today's daily challenge.

4. **Solve it.** Edit the solution file, then `thp test` to run the examples and `thp submit`
   for the full judge and your XP.

## Commands

Run `thp help <command>` for every flag.

### Finding something to solve

| Command | What it does |
|---|---|
| `thp next` | A random problem you haven't tried yet, set up in a folder of its own. Today's daily challenge comes first when it matches. |
| `thp next --retry` | A problem you tried but didn't solve. It asks whether to start from your last attempt or fresh. |
| `thp next --redo` | A problem you've already solved, to practise it again from scratch. Re-solves don't pay XP. |
| `thp daily` | Today's daily challenge. Solving it keeps your streak going. Also `thp today`. |
| `thp pull <slug>` | A problem you know by name, e.g. `thp pull two-sum`. |
| `thp problems` | Lists problems with your progress: ✓ solved, ~ tried, ★ today's daily. |

`next` and `problems` take the same filters:

| Flag | Meaning |
|---|---|
| `--easy`, `--medium`, `--hard` | Difficulty |
| `--kind algo` / `--kind bug-hunt` | Algorithm challenges (the default for `next`) or bug hunts: working code with exactly one bug to find |
| `--topic arrays` | A topic or tag, e.g. `arrays`, `two-pointers`, `dynamic-programming` |
| `-l, --lang go` | Language (default: your `lang` setting) |

```sh
thp next --medium --topic graphs
thp next --kind bug-hunt -l python
thp problems --status attempted
thp problems --all --json
```

Running `thp next` again gives a different problem: it skips the last 10 it gave you.

When it sets up a folder, `next`, `daily` and `pull` take:

| Flag | Meaning |
|---|---|
| `--last` / `--fresh` | Start from your last attempt in this language, or from the starter code |
| `--dir <path>` | Where to create the problem folder (default: the current directory) |
| `--force` | Replace the solution file if the folder already exists |

### Solving

Run these inside a problem folder, or pass its path: `thp test ./two-sum`.

| Command | What it does |
|---|---|
| `thp test` | Runs your solution against the examples on the judge. Nothing is recorded. |
| `thp submit` | Runs every test, hidden ones included, and records the result. The first accepted submit earns the XP. |
| `thp hint` | Shows the hints you've opened and opens the next one. A hint lowers the XP a first solve pays, so it asks first (`--yes` to skip the question). |
| `thp open` | Opens the problem on the website. |

When a test fails, `thp test` shows the input, what was expected and what your code returned:

```console
✗ Example 2
    input     nums = [3,2,4]
              target = 6
    expected  [1,2]
    got       [0,0]
```

### Account and settings

| Command | What it does |
|---|---|
| `thp login` | Signs in by approving this terminal on the website. `--no-browser` prints the link instead of opening it, for SSH sessions. |
| `thp whoami` | Who you're signed in as, and your plan. |
| `thp logout` | Signs this terminal out on the server and removes the saved session. |
| `thp config` | `set`, `get`, `unset` and `list` your settings. See [Configuration](#configuration). |
| `thp completion` | Shell completion for bash, zsh, fish and PowerShell. See `thp completion --help`. |

## Problem folders

`next`, `daily` and `pull` create one folder per problem, named after it:

```
two-sum/
├── README.md     the problem statement, examples and the hints you've opened
├── solution.go   your code: the starter code, or your last attempt
├── go.mod        Go only: makes the folder its own module
└── .thp.json     which problem and language this is
```

`.thp.json` is what lets `test`, `submit`, `hint` and `open` work with no arguments. It also
remembers which site the problem came from. Edit `solution.go` freely, and leave `.thp.json` alone.

Go solutions start with `package solution` so editors and `go vet` accept them. `thp` takes that
line out before sending your code, and the judge's line numbers still match your file.

## Languages

| Language | `--lang` | Solution file |
|---|---|---|
| Python | `python` (`py`) | `solution.py` |
| JavaScript | `javascript` (`js`) | `solution.js` |
| TypeScript | `typescript` (`ts`) | `solution.ts` |
| Go | `go` | `solution.go` |
| Rust | `rust` (`rs`) | `solution.rs` |
| Swift | `swift` | `solution.swift` |
| Java | `java` | `Solution.java` |
| C++ | `cpp` (`c++`) | `solution.cpp` |
| C | `c` | `solution.c` |

Not every problem has starter code in every language. `thp` tells you when that's the case.

## Configuration

Settings are saved with `thp config set <key> <value>`:

| Key | Meaning | Example |
|---|---|---|
| `lang` | Default language for `next`, `daily` and `pull` | `thp config set lang rust` |
| `editor` | Command that opens a new problem folder | `thp config set editor zed`, `thp config set editor "code -n"` |

Environment variables:

| Variable | Meaning |
|---|---|
| `THP_API_URL` | The site to talk to. Default `https://thehappyprogrammer.com`. |
| `XDG_CONFIG_HOME` | Where the `thp` config folder goes. Default `~/.config`. |

Files in `~/.config/thp/`:

| File | Contents |
|---|---|
| `config.json` | Your settings |
| `state.json` | The problems `thp next` gave you recently |
| `credentials` | The session, only on systems without a keychain (permissions `0600`) |

## Signing in and security

`thp login` uses the OAuth 2.0 device flow ([RFC 8628](https://www.rfc-editor.org/rfc/rfc8628)),
the same way the GitHub CLI signs in:

1. `thp` asks the site for a code and shows you the short half, e.g. `WDJB-MJHT`.
2. You approve that code on the website, where you're already signed in.
3. `thp` gets a session token and stores it.

Your password never passes through the terminal. The details:

- **Where the token lives.** In the system keychain: macOS Keychain, Windows Credential Manager,
  or Secret Service (GNOME Keyring, KWallet) on Linux. Where there is none, it goes in
  `~/.config/thp/credentials` with permissions `0600`.
- **What it can do.** The token only works on the site's CLI endpoints, not the rest of your account.
- **Signing it out.** `thp logout` ends the session on the server. You can also sign any CLI session
  out from **Settings** on the website. An account keeps at most 3 CLI sessions; a new login
  signs the oldest out.
- **Only approve codes you asked for.** Never approve a code someone sent you.

To report a vulnerability, see [SECURITY.md](SECURITY.md).

## Scripting

- **Exit codes.** `0` on success, `1` on an error or a failing `test` or `submit`, and `130` when
  interrupted with Ctrl-C. So `thp test && thp submit` submits only when the examples pass.
- **No questions without a terminal.** When stdin isn't a terminal, `thp` asks nothing:
  `next --retry` keeps your last attempt, and `hint` refuses unless you pass `--yes`.
- **JSON.** `thp problems --json` prints machine-readable output.

## Troubleshooting

**"Your session expired or was revoked. Run thp login."**
The session was signed out, from Settings or by a newer login (each account keeps at most 3).
Run `thp login` again.

**"This one needs Pro"**
That problem is for Pro members. `thp next` only picks problems you can open.

**The browser didn't open**
Open the link `thp login` printed, or use `thp login --no-browser`.

**On Linux: errors about the keyring**
Without Secret Service running, `thp` falls back to `~/.config/thp/credentials`. That's expected
on servers and in containers.

**"this problem came from localhost:3000, but thp is using thehappyprogrammer.com"**
The folder was created against another site. Use the same `THP_API_URL` you made it with, or
`thp pull` the problem again.

## Development

```sh
make dev     # ./thp talking to a local site at http://localhost:3000
make build   # ./thp talking to https://thehappyprogrammer.com
make test    # tests, for both builds
make lint    # gofmt, go vet, staticcheck and govulncheck, as CI runs them
```

A dev build is `go build -tags dev ./cmd/thp`, and `thp --version` says when a binary is one.
`THP_API_URL` overrides the default site in either build.

| Path | What's there |
|---|---|
| `cmd/thp` | Entry point |
| `internal/cli` | Cobra commands and terminal output |
| `internal/api` | HTTP client and the `/api/cli/*` endpoints |
| `internal/auth` | Device authorization flow |
| `internal/credentials` | Keychain storage with the file fallback |
| `internal/config` | Settings and recent picks |
| `internal/workspace` | Problem folders and languages |
| `docs/api.md` | The API contract with the website |

Tests run against a fake server, so they need no account and no network. See
[CONTRIBUTING.md](CONTRIBUTING.md) before opening a pull request.

### Releasing

Releases are built by [GoReleaser](https://goreleaser.com) (`.goreleaser.yaml`) when a `v*` tag
is pushed. It builds every binary, publishes the GitHub release and updates the Homebrew cask in
[the-happy-programmer/homebrew-tap](https://github.com/the-happy-programmer/homebrew-tap).

Repository secrets used by `.github/workflows/release.yml`:

| Secret | Purpose |
|---|---|
| `HOMEBREW_TAP_DEPLOY_KEY` | SSH deploy key that can write to the tap repository and nothing else |
| `MACOS_SIGN_P12`, `MACOS_SIGN_PASSWORD` | Optional: Developer ID Application certificate (base64 `.p12`) and its password |
| `MACOS_NOTARY_ISSUER_ID`, `MACOS_NOTARY_KEY_ID`, `MACOS_NOTARY_KEY` | Optional: App Store Connect API key (base64 `.p8`) for notarization |

Without the `MACOS_*` secrets, the macOS binaries are published unsigned and the cask removes
the quarantine flag on install. To check a release locally without publishing anything, run
`goreleaser release --snapshot --clean`.

## License

[MIT](LICENSE) © The Happy Programmer
