// Package cli wires the thp commands together with Cobra.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/the-happy-programmer/thp-cli/internal/api"
	"github.com/the-happy-programmer/thp-cli/internal/config"
	"github.com/the-happy-programmer/thp-cli/internal/credentials"
)

// Version is set at build time: go build -ldflags "-X github.com/the-happy-programmer/thp-cli/internal/cli.Version=v0.1.0"
var Version = "dev"

// errNotLoggedIn and errSessionExpired are the messages people see when there's no usable token.
var (
	errNotLoggedIn    = errors.New("You're not logged in. Run thp login.")
	errSessionExpired = errors.New("Your session expired or was revoked. Run thp login.")
)

// app is what every command needs: where the API is, where tokens and settings live, and
// where input and output go.
type app struct {
	baseURL string
	store   *credentials.Store
	files   config.Files
	in      io.Reader
	out     io.Writer
	errOut  io.Writer
	// interactive is true when stdin is a terminal, so commands may ask questions.
	interactive bool
}

func (a *app) client() *api.Client {
	// Keep this format: the site labels CLI sessions in Settings by the "thp-cli/" prefix and
	// keeps at most 3 per account (a new login signs the oldest out).
	return api.New(a.baseURL, fmt.Sprintf("thp-cli/%s (%s)", Version, runtime.GOOS))
}

// authedClient returns a client carrying the stored token for this host.
func (a *app) authedClient() (*api.Client, error) {
	c := a.client()
	token, err := a.store.Load(c.Host())
	if errors.Is(err, credentials.ErrNotFound) {
		return nil, errNotLoggedIn
	}
	if err != nil {
		return nil, fmt.Errorf("reading stored credentials: %w", err)
	}
	c.Token = token
	return c, nil
}

// friendly turns API errors into what the person should do next.
func (a *app) friendly(err error) error {
	if errors.Is(err, api.ErrUnauthorized) {
		return errSessionExpired
	}
	var se *api.StatusError
	if errors.As(err, &se) && se.Code == "pro_required" {
		return fmt.Errorf("This one needs Pro: %s/pricing", strings.TrimRight(a.baseURL, "/"))
	}
	return err
}

// versionString is what thp --version prints. A dev build says where it points by default.
func versionString() string {
	if api.DevBuild {
		return Version + " (dev build, default site " + api.DefaultBaseURL + ")"
	}
	return Version
}

func newRootCmd(a *app) *cobra.Command {
	root := &cobra.Command{
		Use:           "thp",
		Short:         "The Happy Programmer in your terminal",
		Long:          "Solve The Happy Programmer's algorithm challenges and bug hunts from your own editor.",
		Version:       versionString(),
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetOut(a.out)
	root.SetErr(a.errOut)

	defaultURL := os.Getenv("THP_API_URL")
	if defaultURL == "" {
		defaultURL = api.DefaultBaseURL
	}
	root.PersistentFlags().StringVar(&a.baseURL, "api-url", defaultURL, "base URL of the site (or set THP_API_URL)")
	_ = root.PersistentFlags().MarkHidden("api-url")

	root.AddGroup(
		&cobra.Group{ID: "solve", Title: "Solving:"},
		&cobra.Group{ID: "account", Title: "Account:"},
	)
	for _, c := range []*cobra.Command{
		newNextCmd(a), newDailyCmd(a), newPullCmd(a), newTestCmd(a), newSubmitCmd(a), newHintCmd(a), newOpenCmd(a), newProblemsCmd(a),
	} {
		c.GroupID = "solve"
		root.AddCommand(c)
	}
	for _, c := range []*cobra.Command{newLoginCmd(a), newLogoutCmd(a), newWhoamiCmd(a), newConfigCmd(a)} {
		c.GroupID = "account"
		root.AddCommand(c)
	}
	return root
}

// Execute runs the CLI and returns the process exit code.
func Execute() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	store, err := credentials.Default()
	if err != nil {
		fmt.Fprintln(os.Stderr, "✗", err)
		return 1
	}
	dir, err := config.Dir()
	if err != nil {
		fmt.Fprintln(os.Stderr, "✗", err)
		return 1
	}
	a := &app{
		store:       store,
		files:       config.Files{Dir: dir},
		in:          os.Stdin,
		out:         os.Stdout,
		errOut:      os.Stderr,
		interactive: term.IsTerminal(int(os.Stdin.Fd())),
	}

	if err := newRootCmd(a).ExecuteContext(ctx); err != nil {
		if errors.Is(err, context.Canceled) {
			fmt.Fprintln(os.Stderr)
			return 130
		}
		if errors.Is(err, errFailed) {
			// The command already printed what failed.
			return 1
		}
		fmt.Fprintln(os.Stderr, "✗", err)
		return 1
	}
	return 0
}
