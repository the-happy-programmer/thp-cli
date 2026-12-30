package cli

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/the-happy-programmer/thp-cli/internal/workspace"
)

func newDailyCmd(a *app) *cobra.Command {
	var (
		lang  string
		setup setupFlags
	)

	cmd := &cobra.Command{
		Use:     "daily",
		Aliases: []string{"today"},
		Short:   "Set up today's daily challenge",
		Long: `Set up today's daily challenge in a folder of its own. Solving it keeps your streak going.

Pro members get a Pro problem each day, everyone else a free one. A new one starts at
midnight UTC. thp next also offers the daily first when it matches and you haven't solved it.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			l, err := a.language(lang)
			if err != nil {
				return err
			}
			client, err := a.authedClient()
			if err != nil {
				return err
			}
			d, err := client.GetDaily(cmd.Context(), l.ID)
			if err != nil {
				return a.friendly(err)
			}
			out := cmd.OutOrStdout()

			if d.Solved {
				fmt.Fprintf(out, "✓ You've solved today's daily, %s.%s\n", d.Title, streakNote(d.Streak))
				fmt.Fprintf(out, "  The next one is in %s. Want more now? thp next\n", untilMidnightUTC(time.Now()))
				return nil
			}
			if d.Problem == nil {
				if len(d.Languages) == 0 {
					return fmt.Errorf("Today's daily, %s, can't be solved from the CLI yet.", d.Title)
				}
				return fmt.Errorf("Today's daily, %s, isn't available in %s. It is in %s: try --lang %s",
					d.Title, l.Label, strings.Join(d.Languages, ", "), d.Languages[0])
			}

			// Already set up today: point there rather than refuse.
			dir := filepath.Join(setup.dir, d.Problem.Slug)
			if f, err := workspace.Find(dir); err == nil && f.Meta.Slug == d.Problem.Slug && !setup.force {
				fmt.Fprintf(out, "★ Today's daily, %s, is already in %s\n", d.Title, relPath(f.Dir))
				fmt.Fprintf(out, "  cd %s && thp test\n", relPath(f.Dir))
				return nil
			}

			d.Problem.IsDaily = true
			code, from, err := a.startingCode(d.Problem, setup, false)
			if err != nil {
				return err
			}
			if err := a.setUp(cmd, client, d.Problem, l, code, from, setup); err != nil {
				var exists *workspace.ErrExists
				if errors.As(err, &exists) {
					return fmt.Errorf("%w. It's today's daily: cd there, or pass --force to start over", err)
				}
				return err
			}
			if d.Streak > 0 {
				fmt.Fprintf(out, "  Solve it today to make your streak %d days.\n", d.Streak+1)
			}
			return nil
		},
	}

	cmd.Flags().StringVarP(&lang, "lang", "l", "", "language (default: thp config get lang)")
	setup.register(cmd)
	return cmd
}

func streakNote(streak int) string {
	switch {
	case streak <= 0:
		return ""
	case streak == 1:
		return " Streak: 1 day."
	default:
		return fmt.Sprintf(" Streak: %d days.", streak)
	}
}

// untilMidnightUTC is how long until the next daily, e.g. "7h 12m".
func untilMidnightUTC(now time.Time) string {
	now = now.UTC()
	next := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, time.UTC)
	d := next.Sub(now).Round(time.Minute)
	h, m := int(d.Hours()), int(d.Minutes())%60
	if h == 0 {
		return fmt.Sprintf("%dm", m)
	}
	return fmt.Sprintf("%dh %dm", h, m)
}
