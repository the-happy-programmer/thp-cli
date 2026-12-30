# thp-cli

The Happy Programmer CLI: solve your algorithm challenges and bug hunts in your own code editor.

## Install

```sh
go install github.com/the-happy-programmer/thp-cli/cmd/thp@latest
```

## Quick start

```sh
thp login
thp config set lang go          # once: your default language
thp next --easy                 # a random easy problem you haven't tried
cd two-sum
thp test                        # run the examples
thp submit                      # every test, for XP
```

## Commands

| Command | What it does |
|---|---|
| `thp next` | A random problem you haven't tried, set up in `./<slug>/`. Filters: `--easy/--medium/--hard`, `--kind bug-hunt`, `--topic arrays`, `--lang`. |
| `thp next --retry` | One you tried but didn't solve. Asks whether to start from your last attempt (`--last` / `--fresh` to skip the question). |
| `thp next --redo` | One you've already solved, from scratch. Re-solves don't pay XP. |
| `thp daily` | Today's daily challenge (alias `thp today`). `thp next` also offers it first when it matches and you haven't solved it. |
| `thp pull <slug>` | A problem you know by name (`--last` for your last attempt). |
| `thp test` | Runs your solution against the examples. Nothing is recorded. |
| `thp submit` | Judges every test, hidden ones too, and records it. |
| `thp hint` | Shows the next hint. It lowers the XP, so it asks first (`--yes` to skip). |
| `thp open` | Opens the problem on the website. |
| `thp problems` | Lists problems with your status (`--status todo\|attempted\|solved`, `--all`, `--json`). |
| `thp config set lang go` | Your default language. `thp config set editor zed` opens new problem folders in Zed. |
| `thp login` / `logout` / `whoami` | Account. |

A problem folder holds `README.md` (the problem), the solution file (`solution.go`, `Solution.java`, …)
and `.thp.json`, which tells `test`, `submit` and `hint` which problem it is, so they need no arguments.
`thp next` remembers its last 10 picks and won't repeat them, so running it again gives a different one.

`thp login --no-browser` prints the link instead of opening it (useful over SSH).

The session token is stored in the system keychain (macOS Keychain, Windows Credential Manager,
Secret Service on Linux). Without one it goes in `~/.config/thp/credentials` with permissions 0600.
Settings live in `~/.config/thp/config.json`. Tokens are kept per host.

The API the CLI talks to is in [docs/api.md](docs/api.md).

## Development

```sh
make dev     # ./thp talking to http://localhost:3000
make build   # ./thp talking to https://thehappyprogrammer.com
make test    # tests, for both builds
```

A dev build is just `go build -tags dev ./cmd/thp`; `thp --version` says when a binary is one.
`THP_API_URL` overrides the default site in either build. `go install` makes a normal build.

Layout:

- `cmd/thp`: entry point
- `internal/cli`: Cobra commands
- `internal/auth`: device authorization flow (RFC 8628, Better Auth's `device-authorization` plugin)
- `internal/credentials`: keychain with file fallback
- `internal/api`: HTTP client and the `/api/cli/*` endpoints
- `internal/workspace`: problem folders (README, solution file, `.thp.json`) and languages
- `internal/config`: settings and recent picks

Set the version at build time with
`-ldflags "-X github.com/the-happy-programmer/thp-cli/internal/cli.Version=v0.1.0"`.
