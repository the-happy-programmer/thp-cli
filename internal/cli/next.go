package cli

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/the-happy-programmer/thp-cli/internal/api"
	"github.com/the-happy-programmer/thp-cli/internal/workspace"
)

// setupFlags are what next and pull share about writing the folder.
type setupFlags struct {
	last, fresh, force bool
	dir                string
}

func (s *setupFlags) register(cmd *cobra.Command) {
	cmd.Flags().BoolVar(&s.last, "last", false, "start from your last attempt in this language")
	cmd.Flags().BoolVar(&s.fresh, "fresh", false, "start from the starter code")
	cmd.MarkFlagsMutuallyExclusive("last", "fresh")
	cmd.Flags().BoolVar(&s.force, "force", false, "replace the solution file if the folder already exists")
	cmd.Flags().StringVar(&s.dir, "dir", ".", "where to create the problem folder")
}

func newNextCmd(a *app) *cobra.Command {
	var (
		filters     filterFlags
		setup       setupFlags
		retry, redo bool
	)

	cmd := &cobra.Command{
		Use:   "next",
		Short: "Get a random problem to solve",
		Long: `Pick a random problem and set it up in a folder of its own.

By default it's one you haven't tried yet. --retry picks one you tried but didn't solve,
and offers your last attempt; --redo picks one you've already solved, to practise it again
from scratch (re-solves don't pay XP). Run it again for a different one: it won't repeat
the last few it gave you.`,
		Example: `  thp next --easy --lang go
  thp next --retry
  thp next --redo --medium --topic arrays`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			lang, err := a.language(filters.lang)
			if err != nil {
				return err
			}
			filter, err := filters.filter("algo")
			if err != nil {
				return err
			}
			filter.Language = lang.ID
			filter.Status = "todo"
			if retry {
				filter.Status = "attempted"
			}
			if redo {
				filter.Status = "solved"
			}

			client, err := a.authedClient()
			if err != nil {
				return err
			}
			state, err := a.files.LoadState()
			if err != nil {
				return err
			}

			filter.Exclude = state.Recent
			p, err := client.NextProblem(cmd.Context(), filter)
			if errors.Is(err, api.ErrNoMatch) && len(filter.Exclude) > 0 {
				// Everything left was picked recently: allow a repeat rather than nothing.
				filter.Exclude = nil
				p, err = client.NextProblem(cmd.Context(), filter)
			}
			if errors.Is(err, api.ErrNoMatch) {
				return noMatch(filter, lang)
			}
			if err != nil {
				return a.friendly(err)
			}

			code, from, err := a.startingCode(p, setup, redo)
			if err != nil {
				return err
			}
			if err := a.setUp(cmd, client, p, lang, code, from, setup); err != nil {
				return err
			}

			state.Remember(p.Slug)
			if err := a.files.SaveState(state); err != nil {
				fmt.Fprintf(a.errOut, "! Couldn't save recent picks: %v\n", err)
			}
			return nil
		},
	}

	filters.register(cmd)
	setup.register(cmd)
	cmd.Flags().BoolVar(&retry, "retry", false, "a problem you tried but haven't solved")
	cmd.Flags().BoolVar(&redo, "redo", false, "a problem you've already solved")
	cmd.MarkFlagsMutuallyExclusive("retry", "redo")
	return cmd
}

func noMatch(f api.Filter, lang workspace.Language) error {
	what := describe(f, lang)
	switch f.Status {
	case "attempted":
		return fmt.Errorf("No unfinished %s to retry. Try thp next for a new one.", what)
	case "solved":
		return fmt.Errorf("You haven't solved any %s yet, so there's nothing to redo.", what)
	default:
		return fmt.Errorf("No new %s left: you've tried them all. Try --retry, --redo or another difficulty.", what)
	}
}

// startingCode decides what goes in the solution file: the starter code, or the last attempt
// when asked for (--last) or chosen at the prompt. A redo always starts fresh.
func (a *app) startingCode(p *api.Problem, s setupFlags, redo bool) (code, from string, err error) {
	starter := func() (string, string, error) { return p.StarterCode, "starter", nil }
	if s.fresh || redo || p.LastAttempt == nil {
		if s.last && p.LastAttempt == nil {
			fmt.Fprintf(a.errOut, "! No earlier attempt in %s, starting fresh.\n", p.Language)
		}
		return starter()
	}
	useLast := s.last
	if !s.last {
		if !a.interactive {
			// Without a terminal to ask on, keep the work they already did.
			useLast = true
		} else {
			fmt.Fprintf(a.out, "↻ %s · %s · tried %s, %d/%d tests passed\n",
				p.Title, titleCase(p.Difficulty), ago(p.LastAttempt.CreatedAt), p.LastAttempt.Passed, p.LastAttempt.Total)
		ask:
			for {
				answer, err := a.ask("  Start from your last attempt or fresh? [last/fresh] ")
				if err != nil {
					return "", "", err
				}
				switch strings.ToLower(answer) {
				case "", "l", "last":
					useLast = true
					break ask
				case "f", "fresh":
					useLast = false
					break ask
				}
			}
		}
	}
	if useLast {
		return p.LastAttempt.Code, "last", nil
	}
	return starter()
}

// setUp writes the problem folder and says what's in it.
func (a *app) setUp(cmd *cobra.Command, client *api.Client, p *api.Problem, lang workspace.Language, code, from string, s setupFlags) error {
	dir := filepath.Join(s.dir, p.Slug)
	folder, err := workspace.Create(dir, p, lang, code, client.Host(), s.force)
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()

	head := fmt.Sprintf("%s · %s", p.Title, titleCase(p.Difficulty))
	if p.Kind == "bug-hunt" {
		head += " · Bug hunt"
	}
	switch {
	case p.Status == "solved":
		head += " · solved before, no XP"
	case p.XP > 0:
		head += fmt.Sprintf(" · +%d XP", p.XP)
	}
	mark := "✓"
	if p.IsDaily {
		mark = "★"
		head = "Daily challenge: " + head
	}
	fmt.Fprintf(out, "%s %s\n", mark, head)

	what := "your starting code"
	if p.Kind == "bug-hunt" {
		what = "the broken code: find the bug"
	}
	if from == "last" {
		what = fmt.Sprintf("your last attempt (%d/%d passed)", p.LastAttempt.Passed, p.LastAttempt.Total)
	}
	shown := relPath(folder.Dir)
	fmt.Fprintf(out, "  Created %s%c\n", shown, filepath.Separator)
	fmt.Fprintf(out, "    %-14s the problem\n", "README.md")
	fmt.Fprintf(out, "    %-14s %s\n", lang.File, what)
	fmt.Fprintf(out, "  Next: cd %s && thp test\n", shown)

	a.openEditor(folder.Dir)
	return nil
}

func titleCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// ago turns an ISO timestamp into "3 days ago".
func ago(iso string) string {
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return "before"
	}
	d := time.Since(t)
	plural := func(n int, unit string) string {
		if n == 1 {
			return fmt.Sprintf("1 %s ago", unit)
		}
		return fmt.Sprintf("%d %ss ago", n, unit)
	}
	switch {
	case d < time.Hour:
		return "just now"
	case d < 24*time.Hour:
		return plural(int(d.Hours()), "hour")
	case d < 30*24*time.Hour:
		return plural(int(d.Hours()/24), "day")
	default:
		return "on " + t.Format("2 Jan 2006")
	}
}
