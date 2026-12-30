package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/the-happy-programmer/thp-cli/internal/config"
	"github.com/the-happy-programmer/thp-cli/internal/workspace"
)

func newConfigCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "See or change your settings",
		Example: `  thp config set lang go
  thp config set editor zed
  thp config list`,
	}

	set := &cobra.Command{
		Use:       "set <key> <value>",
		Short:     "Change a setting",
		Args:      cobra.ExactArgs(2),
		ValidArgs: config.SortedKeys(),
		RunE: func(cmd *cobra.Command, args []string) error {
			key, value := args[0], args[1]
			if key == "lang" {
				l, err := workspace.LookupLanguage(value)
				if err != nil {
					return err
				}
				value = l.ID
			}
			s, err := a.files.LoadSettings()
			if err != nil {
				return err
			}
			if err := s.Set(key, value); err != nil {
				return err
			}
			if err := a.files.SaveSettings(s); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "✓ %s = %s\n", key, value)
			return nil
		},
	}

	get := &cobra.Command{
		Use:       "get <key>",
		Short:     "Show a setting",
		Args:      cobra.ExactArgs(1),
		ValidArgs: config.SortedKeys(),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := a.files.LoadSettings()
			if err != nil {
				return err
			}
			v, err := s.Get(args[0])
			if err != nil {
				return err
			}
			fmt.Fprintln(cmd.OutOrStdout(), v)
			return nil
		},
	}

	unset := &cobra.Command{
		Use:       "unset <key>",
		Short:     "Clear a setting",
		Args:      cobra.ExactArgs(1),
		ValidArgs: config.SortedKeys(),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := a.files.LoadSettings()
			if err != nil {
				return err
			}
			if err := s.Set(args[0], ""); err != nil {
				return err
			}
			return a.files.SaveSettings(s)
		},
	}

	list := &cobra.Command{
		Use:   "list",
		Short: "Show every setting",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := a.files.LoadSettings()
			if err != nil {
				return err
			}
			for _, k := range config.SortedKeys() {
				v, _ := s.Get(k)
				if v == "" {
					v = "(not set)"
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%-7s %-12s %s\n", k, v, config.Keys[k])
			}
			return nil
		},
	}

	cmd.AddCommand(set, get, unset, list)
	return cmd
}
