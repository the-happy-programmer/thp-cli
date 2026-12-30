package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/the-happy-programmer/thp-cli/internal/api"
	"github.com/the-happy-programmer/thp-cli/internal/workspace"
)

func newProblemsCmd(a *app) *cobra.Command {
	var (
		filters filterFlags
		status  string
		all     bool
		asJSON  bool
	)

	cmd := &cobra.Command{
		Use:   "problems",
		Short: "List problems",
		Example: `  thp problems --easy
  thp problems --kind bug-hunt --status todo`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			filter, err := filters.filter("")
			if err != nil {
				return err
			}
			if filters.lang != "" {
				l, err := workspace.LookupLanguage(filters.lang)
				if err != nil {
					return err
				}
				filter.Language = l.ID
			}
			switch status {
			case "", "todo", "attempted", "solved":
				filter.Status = status
			default:
				return fmt.Errorf("unknown status %q (use todo, attempted or solved)", status)
			}

			client, err := a.authedClient()
			if err != nil {
				return err
			}
			var problems []api.ProblemSummary
			cursor := ""
			for {
				page, next, err := client.ListProblems(cmd.Context(), filter, cursor)
				if err != nil {
					return a.friendly(err)
				}
				problems = append(problems, page...)
				cursor = next
				if !all || cursor == "" {
					break
				}
			}

			out := cmd.OutOrStdout()
			if asJSON {
				enc := json.NewEncoder(out)
				enc.SetIndent("", "  ")
				return enc.Encode(problems)
			}
			if len(problems) == 0 {
				fmt.Fprintln(out, "No problems match.")
				return nil
			}
			w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "\tSLUG\tTITLE\tDIFFICULTY\tTOPIC\tXP")
			for _, p := range problems {
				xp := ""
				if p.XP > 0 {
					xp = fmt.Sprintf("+%d", p.XP)
				}
				if p.Locked {
					xp = "Pro"
				}
				topic := p.Category
				if p.Kind == "bug-hunt" {
					topic = strings.TrimSpace("bug hunt " + topic)
				}
				title := p.Title
				if p.IsDaily {
					title = "★ " + title
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", statusMark(p.Status), p.Slug, title, p.Difficulty, topic, xp)
			}
			if err := w.Flush(); err != nil {
				return err
			}
			if cursor != "" {
				fmt.Fprintln(out, "\nMore problems: thp problems --all")
			}
			fmt.Fprintln(out, "\n✓ solved  ~ tried  ★ today's daily    thp pull <slug> to start one")
			return nil
		},
	}

	filters.register(cmd)
	cmd.Flags().StringVar(&status, "status", "", "todo, attempted or solved")
	cmd.Flags().BoolVar(&all, "all", false, "fetch every page")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	return cmd
}

func statusMark(s string) string {
	switch s {
	case "solved":
		return "✓"
	case "attempted":
		return "~"
	}
	return " "
}
