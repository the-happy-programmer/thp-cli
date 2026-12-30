package cli

import (
	"fmt"
	"io"

	"github.com/pkg/browser"
	"github.com/spf13/cobra"

	"github.com/the-happy-programmer/thp-cli/internal/auth"
	"github.com/the-happy-programmer/thp-cli/internal/credentials"
)

func init() {
	// pkg/browser echoes the opener's output to the terminal; keep ours clean.
	browser.Stdout = io.Discard
	browser.Stderr = io.Discard
}

// openBrowser is a variable so tests don't open real browser tabs.
var openBrowser = browser.OpenURL

func newLoginCmd(a *app) *cobra.Command {
	var noBrowser bool

	cmd := &cobra.Command{
		Use:   "login",
		Short: "Log in to The Happy Programmer",
		Long: `Log in by approving this terminal on the website.

thp shows a code and opens the site in your browser. Check the code matches and press
Approve. The session is saved in your system keychain.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			out := cmd.OutOrStdout()
			client := a.client()

			code, err := auth.RequestCode(ctx, client)
			if err != nil {
				return err
			}

			fmt.Fprintf(out, "! Your code: %s\n", code.DisplayCode())
			if noBrowser || openBrowser(code.BrowserURL()) != nil {
				fmt.Fprintf(out, "  Open %s and enter the code.\n", code.VerificationURI)
			} else {
				fmt.Fprintf(out, "  Opening %s …\n", code.VerificationURI)
			}
			fmt.Fprintln(out, "  Waiting for you to approve it in the browser (Ctrl-C to cancel)")

			token, err := auth.PollToken(ctx, client, code)
			if err != nil {
				return err
			}

			where, err := a.store.Save(client.Host(), token.AccessToken)
			if err != nil {
				return fmt.Errorf("logged in, but couldn't save the session: %w", err)
			}

			client.Token = token.AccessToken
			if m, err := fetchMe(ctx, client); err == nil && m.Email != "" {
				fmt.Fprintf(out, "✓ Logged in as %s\n", m.label())
			} else {
				fmt.Fprintln(out, "✓ Logged in")
			}
			if where == credentials.InFile {
				fmt.Fprintf(out, "  No system keychain found, so the session is saved in %s\n", a.store.Path)
			}
			return nil
		},
	}

	cmd.Flags().BoolVar(&noBrowser, "no-browser", false, "print the link instead of opening a browser")
	return cmd
}
