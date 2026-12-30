package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/the-happy-programmer/thp-cli/internal/api"
	"github.com/the-happy-programmer/thp-cli/internal/workspace"
)

// ask prints question and returns the trimmed answer typed on stdin.
func (a *app) ask(question string) (string, error) {
	fmt.Fprint(a.out, question)
	line, err := bufio.NewReader(a.in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// confirm asks a yes/no question that defaults to no.
func (a *app) confirm(question string) (bool, error) {
	answer, err := a.ask(question + " [y/N] ")
	if err != nil {
		return false, err
	}
	answer = strings.ToLower(answer)
	return answer == "y" || answer == "yes", nil
}

// language picks the --lang flag, else the configured default.
func (a *app) language(flag string) (workspace.Language, error) {
	if flag == "" {
		settings, err := a.files.LoadSettings()
		if err != nil {
			return workspace.Language{}, err
		}
		flag = settings.Lang
	}
	if flag == "" {
		return workspace.Language{}, errors.New("Pick a language with --lang go, or set a default: thp config set lang go")
	}
	return workspace.LookupLanguage(flag)
}

// filterFlags are the problem filters next and problems share.
type filterFlags struct {
	easy, medium, hard bool
	kind, topic, lang  string
}

func (f *filterFlags) register(cmd *cobra.Command) {
	cmd.Flags().BoolVar(&f.easy, "easy", false, "easy problems only")
	cmd.Flags().BoolVar(&f.medium, "medium", false, "medium problems only")
	cmd.Flags().BoolVar(&f.hard, "hard", false, "hard problems only")
	cmd.MarkFlagsMutuallyExclusive("easy", "medium", "hard")
	cmd.Flags().StringVar(&f.kind, "kind", "", "algo or bug-hunt")
	cmd.Flags().StringVar(&f.topic, "topic", "", "a topic or tag, e.g. arrays")
	cmd.Flags().StringVarP(&f.lang, "lang", "l", "", "language (default: thp config get lang)")
}

func (f *filterFlags) difficulty() string {
	switch {
	case f.easy:
		return "easy"
	case f.medium:
		return "medium"
	case f.hard:
		return "hard"
	}
	return ""
}

func normalizeKind(kind string) (string, error) {
	switch strings.ToLower(strings.ReplaceAll(kind, "_", "-")) {
	case "":
		return "", nil
	case "algo", "algos", "algorithm", "algorithms":
		return "algo", nil
	case "bug-hunt", "bug-hunts", "bughunt", "bug":
		return "bug-hunt", nil
	}
	return "", fmt.Errorf("unknown kind %q (use algo or bug-hunt)", kind)
}

func (f *filterFlags) filter(defaultKind string) (api.Filter, error) {
	kind, err := normalizeKind(f.kind)
	if err != nil {
		return api.Filter{}, err
	}
	if kind == "" {
		kind = defaultKind
	}
	return api.Filter{Kind: kind, Difficulty: f.difficulty(), Topic: f.topic}, nil
}

// describe is how a filter reads in a sentence: "easy Go algos about arrays".
func describe(f api.Filter, lang workspace.Language) string {
	parts := []string{}
	if f.Difficulty != "" {
		parts = append(parts, f.Difficulty)
	}
	parts = append(parts, lang.Label)
	if f.Kind == "bug-hunt" {
		parts = append(parts, "bug hunts")
	} else {
		parts = append(parts, "algos")
	}
	s := strings.Join(parts, " ")
	if f.Topic != "" {
		s += " about " + f.Topic
	}
	return s
}

// folderFor finds the problem folder in the optional [dir] argument or the working directory.
func folderFor(args []string) (*workspace.Folder, error) {
	dir := "."
	if len(args) > 0 {
		dir = args[0]
	}
	return workspace.Find(dir)
}

// clientFor returns a logged-in client and refuses a folder pulled from another site.
func (a *app) clientFor(f *workspace.Folder) (*api.Client, error) {
	client, err := a.authedClient()
	if err != nil {
		return nil, err
	}
	if f.Meta.Host != "" && f.Meta.Host != client.Host() {
		return nil, fmt.Errorf("this problem came from %s, but thp is using %s (THP_API_URL)", f.Meta.Host, client.Host())
	}
	return client, nil
}

// relPath shows dir relative to the working directory when that's shorter.
func relPath(dir string) string {
	wd, err := os.Getwd()
	if err != nil {
		return dir
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	rel, err := filepath.Rel(wd, dir)
	if err != nil || strings.HasPrefix(rel, "..") {
		return dir
	}
	return "." + string(filepath.Separator) + rel
}

// openEditor starts the configured editor on dir without waiting for it.
func (a *app) openEditor(dir string) {
	settings, err := a.files.LoadSettings()
	if err != nil || settings.Editor == "" {
		return
	}
	fields := strings.Fields(settings.Editor)
	cmd := exec.Command(fields[0], append(fields[1:], dir)...)
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(a.errOut, "! Couldn't open %s: %v\n", settings.Editor, err)
		return
	}
	_ = cmd.Process.Release()
}

var statusLabels = map[string]string{
	"accepted":              "Accepted",
	"wrong_answer":          "Wrong answer",
	"time_limit_exceeded":   "Time limit exceeded",
	"memory_limit_exceeded": "Memory limit exceeded",
	"runtime_error":         "Runtime error",
	"compilation_error":     "Compile error",
	"pending":               "Pending",
}

func statusLabel(s string) string {
	if l, ok := statusLabels[s]; ok {
		return l
	}
	return s
}

// printTest shows one test's details, indented under its ✓/✗ line.
func printTest(w io.Writer, t api.TestResult) {
	field := func(label, value string) {
		if value == "" {
			return
		}
		lines := strings.Split(strings.TrimRight(value, "\n"), "\n")
		fmt.Fprintf(w, "    %-9s %s\n", label, lines[0])
		for _, l := range lines[1:] {
			fmt.Fprintf(w, "    %-9s %s\n", "", l)
		}
	}
	field("input", t.Input)
	field("expected", t.ExpectedOutput)
	field("got", t.Output)
	field("error", t.Error)
	field("stdout", t.Stdout)
}

// printBlock shows a compile error or the code's own output under a heading.
func printBlock(w io.Writer, heading, body string) {
	body = strings.TrimRight(body, "\n")
	if body == "" {
		return
	}
	if heading != "" {
		fmt.Fprintf(w, "\n%s\n", heading)
	}
	for _, l := range strings.Split(body, "\n") {
		fmt.Fprintf(w, "  %s\n", l)
	}
}

func runtimeSuffix(r *api.RunResult) string {
	if r.Runtime == nil {
		return ""
	}
	return fmt.Sprintf(" · %d ms", *r.Runtime)
}
