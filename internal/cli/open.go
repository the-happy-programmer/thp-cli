package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"
)

func newOpenCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "open [dir]",
		Short: "Open this problem on the website",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			folder, err := folderFor(args)
			if err != nil {
				return err
			}
			if folder.Meta.URL == "" {
				return errors.New("this folder doesn't say where the problem is on the site")
			}
			if err := openBrowser(folder.Meta.URL); err != nil {
				fmt.Fprintf(cmd.OutOrStdout(), "Open %s\n", folder.Meta.URL)
			}
			return nil
		},
	}
}
