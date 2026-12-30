package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/the-happy-programmer/thp-cli/internal/workspace"
)

func newHintCmd(a *app) *cobra.Command {
	var yes bool

	cmd := &cobra.Command{
		Use:   "hint [dir]",
		Short: "Show the next hint (lowers the XP)",
		Long: `Show the hints you've opened and open the next one. Each hint lowers the XP a first
solve pays, so thp asks first unless you pass --yes. Opened hints are added to README.md.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			folder, err := folderFor(args)
			if err != nil {
				return err
			}
			client, err := a.clientFor(folder)
			if err != nil {
				return err
			}
			p, err := client.GetProblem(cmd.Context(), folder.Meta.Slug, folder.Meta.Language)
			if err != nil {
				return a.friendly(err)
			}
			out := cmd.OutOrStdout()

			for i, h := range p.HintsRevealed {
				fmt.Fprintf(out, "Hint %d of %d\n  %s\n\n", i+1, p.HintCount, indent(h))
			}
			next := len(p.HintsRevealed)
			if next >= p.HintCount {
				if p.HintCount == 0 {
					fmt.Fprintln(out, "This problem has no hints.")
				} else {
					fmt.Fprintln(out, "That's every hint.")
				}
				return nil
			}

			if !yes && p.XP > 0 {
				question := fmt.Sprintf("Hint %d of %d lowers the XP for this problem from %d to %d. Open it?",
					next+1, p.HintCount, p.XP, p.XPAfterNextHint)
				if !a.interactive {
					return errors.New(question + " Pass --yes to open it without asking.")
				}
				ok, err := a.confirm(question)
				if err != nil {
					return err
				}
				if !ok {
					return nil
				}
			}

			h, err := client.RevealHint(cmd.Context(), folder.Meta.Slug, next)
			if err != nil {
				return a.friendly(err)
			}
			fmt.Fprintf(out, "Hint %d of %d\n  %s\n", h.Index+1, p.HintCount, indent(h.Hint))

			// Keep the README's list of opened hints current.
			if lang, err := workspace.LookupLanguage(folder.Meta.Language); err == nil {
				p.HintsRevealed = append(p.HintsRevealed, h.Hint)
				p.XP = h.XP
				_ = os.WriteFile(filepath.Join(folder.Dir, "README.md"), []byte(workspace.Readme(p, lang)), 0o644)
			}
			return nil
		},
	}

	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "open the hint without asking")
	return cmd
}

func indent(s string) string {
	return strings.ReplaceAll(strings.TrimSpace(s), "\n", "\n  ")
}
