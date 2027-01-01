package cli

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/spf13/cobra"

	"github.com/the-happy-programmer/thp-cli/internal/api"
	"github.com/the-happy-programmer/thp-cli/internal/workspace"
)

// errFailed makes the process exit 1 after the results were already printed, so scripts and
// editors can tell a failing run from a passing one.
var errFailed = errors.New("")

func newTestCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "test [dir]",
		Short: "Run your solution against the examples",
		Long:  "Run the solution in this problem folder against its examples on the judge. Nothing is recorded.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			folder, client, code, err := a.prepare(args)
			if err != nil {
				return err
			}
			lang, _ := workspace.LookupLanguage(folder.Meta.Language)
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Testing %s in %s…\n", folder.Meta.Title, lang.Label)

			r, err := client.Run(cmd.Context(), folder.Meta.Slug, folder.Meta.Language, code)
			if err != nil {
				return a.friendly(err)
			}
			pointAtFile(r, folder)
			printRun(out, r)
			if r.Status != "accepted" {
				return errFailed
			}
			return nil
		},
	}
}

func newSubmitCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "submit [dir]",
		Short: "Submit your solution",
		Long:  "Judge the solution in this problem folder against every test, hidden ones included, and record it.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			folder, client, code, err := a.prepare(args)
			if err != nil {
				return err
			}
			lang, _ := workspace.LookupLanguage(folder.Meta.Language)
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Submitting %s in %s…\n", folder.Meta.Title, lang.Label)

			s, err := client.Submit(cmd.Context(), folder.Meta.Slug, folder.Meta.Language, code)
			var se *api.StatusError
			if errors.As(err, &se) && se.Status == http.StatusConflict {
				// Submit gave up waiting on its own first attempt, which the site is still judging.
				return fmt.Errorf("Your submit is still being judged. See the result at %s", folder.Meta.URL)
			}
			if err != nil {
				return a.friendly(err)
			}
			pointAtFile(&s.Result, folder)
			printSubmit(out, s)
			if s.Result.Status != "accepted" {
				return errFailed
			}
			return nil
		},
	}
}

// prepare finds the problem folder, a client for its site and the code to send.
func (a *app) prepare(args []string) (*workspace.Folder, *api.Client, string, error) {
	folder, err := folderFor(args)
	if err != nil {
		return nil, nil, "", err
	}
	client, err := a.clientFor(folder)
	if err != nil {
		return nil, nil, "", err
	}
	code, err := folder.ReadSolution()
	if err != nil {
		return nil, nil, "", err
	}
	return folder, client, code, nil
}

// printRun shows every example: ✓, or ✗ with what went wrong.
func printRun(w io.Writer, r *api.RunResult) {
	// The code didn't build (or ran no test at all): only the error matters, not each example.
	if r.Status == "compilation_error" || (r.Error != "" && len(r.Results) == 0) {
		fmt.Fprintf(w, "✗ %s\n", statusLabel(r.Status))
		printBlock(w, "", r.Error)
		printBlock(w, "Output", r.Stdout)
		printBlock(w, "Stderr", r.Stderr)
		return
	}
	for i, t := range r.Results {
		if t.Passed {
			fmt.Fprintf(w, "✓ Example %d\n", i+1)
			continue
		}
		fmt.Fprintf(w, "✗ Example %d\n", i+1)
		printTest(w, t)
	}
	printBlock(w, "Error", r.Error)
	printBlock(w, "Output outside the tests", r.Stdout)
	printBlock(w, "Stderr", r.Stderr)

	fmt.Fprintln(w)
	if r.Status == "accepted" {
		fmt.Fprintf(w, "All %d examples pass%s. Run thp submit to check every test.\n", r.Total, runtimeSuffix(r))
		return
	}
	fmt.Fprintf(w, "%s · %d/%d examples pass%s\n", statusLabel(r.Status), r.Passed, r.Total, runtimeSuffix(r))
}

// printSubmit shows the verdict and, on a failure, the first failing test.
func printSubmit(w io.Writer, s *api.SubmitResult) {
	r := &s.Result
	if r.Status == "accepted" {
		line := fmt.Sprintf("✓ Accepted · %d/%d tests%s", r.Passed, r.Total, runtimeSuffix(r))
		switch {
		case s.XPAwarded > 0:
			line += fmt.Sprintf(" · +%d XP", s.XPAwarded)
		case !s.FirstSolve:
			line += " · Solved again"
		}
		fmt.Fprintln(w, line)
		if s.RankUp != nil {
			fmt.Fprintf(w, "★ %s\n", s.RankUp.Title)
			if s.RankUp.Body != "" {
				fmt.Fprintf(w, "  %s\n", s.RankUp.Body)
			}
		}
		return
	}

	fmt.Fprintf(w, "✗ %s · %d/%d tests passed%s\n", statusLabel(r.Status), r.Passed, r.Total, runtimeSuffix(r))
	for _, t := range r.Results {
		if t.Passed {
			continue
		}
		if t.Input == "" && t.ExpectedOutput == "" {
			fmt.Fprintln(w, "  Failed on a hidden test.")
			if t.Error != "" {
				printTest(w, api.TestResult{Error: t.Error})
			}
		} else {
			fmt.Fprintln(w, "  First failing test:")
			printTest(w, t)
		}
		break
	}
	printBlock(w, "Error", r.Error)
}

// pointAtFile names the solution file in Go errors where the judge says ./main.go, so an editor
// can jump to the line (the lines already match: see workspace.StripGoPackage).
func pointAtFile(r *api.RunResult, f *workspace.Folder) {
	if f.Meta.Language != "go" {
		return
	}
	fix := func(s string) string { return strings.ReplaceAll(s, "./main.go:", f.Meta.File+":") }
	r.Error = fix(r.Error)
	for i := range r.Results {
		r.Results[i].Error = fix(r.Results[i].Error)
	}
}
