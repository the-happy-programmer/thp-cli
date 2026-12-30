# Contributing

Thanks for helping. Bug reports, fixes and small features are all welcome.

## Before you start

- For anything bigger than a bug fix, open an issue first so we can agree on the approach.
- Security problems go through [SECURITY.md](SECURITY.md), not issues.

## Setup

You need Go (the version in `go.mod`; `go` downloads it for you if yours is older).

```sh
make dev     # ./thp built against a local site at http://localhost:3000
make test    # tests, for both builds
make lint    # gofmt, go vet, staticcheck, govulncheck
```

The CLI talks to thehappyprogrammer.com through the API in [docs/api.md](docs/api.md). Tests run
against a fake server (`internal/cli/cli_test.go`), so they need no account and no network.

## Pull requests

- One change per PR, with tests. `make test lint` must pass: CI runs the same checks.
- Keep the user-facing wording plain and short, like the rest of the CLI.
- New dependencies need a good reason: prefer the standard library.
- `main` is protected: changes land through pull requests once the `test` check passes.
