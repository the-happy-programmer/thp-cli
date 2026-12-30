package cli

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/spf13/cobra"

	"github.com/the-happy-programmer/thp-cli/internal/api"
	"github.com/the-happy-programmer/thp-cli/internal/credentials"
)

// me is GET /api/cli/me: who the token belongs to.
type me struct {
	Name     string `json:"name"`
	Username string `json:"username"`
	Email    string `json:"email"`
	IsPro    bool   `json:"isPro"`
}

func (m *me) label() string {
	if m.Name == "" {
		return m.Email
	}
	return fmt.Sprintf("%s (%s)", m.Name, m.Email)
}

// fetchMe returns the signed-in user. The CLI token only works on /api/cli/*, so this is the
// CLI's own endpoint rather than Better Auth's get-session.
func fetchMe(ctx context.Context, c *api.Client) (*me, error) {
	var m me
	if err := c.JSON(ctx, http.MethodGet, "/api/cli/me", nil, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func newWhoamiCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "whoami",
		Short: "Show who you're logged in as",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := a.authedClient()
			if err != nil {
				return err
			}
			m, err := fetchMe(cmd.Context(), client)
			if err != nil {
				return a.friendly(err)
			}
			plan := "Free"
			if m.IsPro {
				plan = "Pro"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Logged in to %s as %s · %s\n", client.Host(), m.label(), plan)
			return nil
		},
	}
}

func newLogoutCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "logout",
		Short: "Log out and remove the saved session",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			out := cmd.OutOrStdout()
			client, err := a.authedClient()
			if errors.Is(err, errNotLoggedIn) {
				fmt.Fprintln(out, "You're not logged in.")
				return nil
			}
			if err != nil {
				return err
			}

			// End the session on the server. A 401 means it was already gone, which is fine. If the
			// server can't be reached, still forget the token locally, but say so.
			err = client.JSON(cmd.Context(), http.MethodPost, "/api/cli/logout", nil, nil)
			if err != nil && !errors.Is(err, api.ErrUnauthorized) {
				fmt.Fprintf(cmd.ErrOrStderr(), "! Couldn't end the session on the server (%v).\n  You can sign it out from Settings on the website.\n", err)
			}

			if err := a.store.Delete(client.Host()); err != nil && !errors.Is(err, credentials.ErrNotFound) {
				return fmt.Errorf("couldn't remove the saved session: %w", err)
			}
			fmt.Fprintln(out, "✓ Logged out")
			return nil
		},
	}
}
