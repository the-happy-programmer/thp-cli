package cli

import (
	"github.com/spf13/cobra"
)

func newPullCmd(a *app) *cobra.Command {
	var (
		lang  string
		setup setupFlags
	)

	cmd := &cobra.Command{
		Use:   "pull <slug>",
		Short: "Set up a problem you know by name",
		Long: `Set up a problem in a folder of its own: README.md with the problem, and a solution
file with the starter code. --last starts from your last attempt in that language instead.`,
		Example: `  thp pull two-sum --lang go
  thp pull valid-parentheses --last`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			l, err := a.language(lang)
			if err != nil {
				return err
			}
			client, err := a.authedClient()
			if err != nil {
				return err
			}
			p, err := client.GetProblem(cmd.Context(), args[0], l.ID)
			if err != nil {
				return a.friendly(err)
			}
			// Unlike next --retry, pull doesn't ask: fresh unless --last.
			if !setup.last {
				setup.fresh = true
			}
			code, from, err := a.startingCode(p, setup, false)
			if err != nil {
				return err
			}
			return a.setUp(cmd, client, p, l, code, from, setup)
		},
	}

	cmd.Flags().StringVarP(&lang, "lang", "l", "", "language (default: thp config get lang)")
	setup.register(cmd)
	return cmd
}
