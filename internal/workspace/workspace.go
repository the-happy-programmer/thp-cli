// Package workspace lays a problem out on disk (README, solution file, .thp.json) and finds it
// again for test, submit and hint.
package workspace

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/the-happy-programmer/thp-cli/internal/api"
)

// MetaFile marks a problem folder and says which problem and language it holds.
const MetaFile = ".thp.json"

// Language is one the judge runs problems in.
type Language struct {
	ID    string // the API's name, e.g. "cpp"
	Label string // e.g. "C++"
	File  string // the solution file, e.g. "solution.cpp"
}

// Languages are the judged problem languages (the site's problemLanguages).
var Languages = []Language{
	{"python", "Python", "solution.py"},
	{"javascript", "JavaScript", "solution.js"},
	{"typescript", "TypeScript", "solution.ts"},
	{"go", "Go", "solution.go"},
	{"rust", "Rust", "solution.rs"},
	{"swift", "Swift", "solution.swift"},
	{"java", "Java", "Solution.java"},
	{"cpp", "C++", "solution.cpp"},
	{"c", "C", "solution.c"},
}

var aliases = map[string]string{
	"py": "python", "python3": "python",
	"js": "javascript", "node": "javascript",
	"ts":     "typescript",
	"golang": "go",
	"rs":     "rust",
	"c++":    "cpp", "cxx": "cpp",
}

// LookupLanguage accepts a language's name, label or a common short form (py, ts, c++, …).
func LookupLanguage(name string) (Language, error) {
	n := strings.ToLower(strings.TrimSpace(name))
	if a, ok := aliases[n]; ok {
		n = a
	}
	for _, l := range Languages {
		if n == l.ID || n == strings.ToLower(l.Label) {
			return l, nil
		}
	}
	ids := make([]string, len(Languages))
	for i, l := range Languages {
		ids[i] = l.ID
	}
	return Language{}, fmt.Errorf("unknown language %q (try one of: %s)", name, strings.Join(ids, ", "))
}

// Meta is the contents of .thp.json.
type Meta struct {
	Slug     string `json:"slug"`
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	Language string `json:"language"`
	File     string `json:"file"`
	URL      string `json:"url"`
	// Host is the site the problem came from, so test and submit use the right login.
	Host string `json:"host"`
}

// Folder is a problem folder found on disk.
type Folder struct {
	Dir  string
	Meta Meta
}

// SolutionPath is the solution file's full path.
func (f *Folder) SolutionPath() string { return filepath.Join(f.Dir, f.Meta.File) }

// ReadSolution returns the code to run or submit, as the judge expects it.
func (f *Folder) ReadSolution() (string, error) {
	data, err := os.ReadFile(f.SolutionPath())
	if err != nil {
		return "", err
	}
	code := string(data)
	if f.Meta.Language == "go" {
		code = StripGoPackage(code)
	}
	if strings.TrimSpace(code) == "" {
		return "", fmt.Errorf("%s is empty", f.Meta.File)
	}
	return code, nil
}

// The judge's Go starter code has no package clause: it supplies its own. Locally the file needs
// one, or editors flag it and a parent Go project's build breaks, so the CLI adds one on the way
// in and blanks it on the way out. Blanking (not deleting) keeps every line where it was, so the
// judge's line numbers match the file.

const goPackage = "package solution"

// goModFile makes a Go problem folder its own module, kept out of any project around it. The go
// line matches the judge's Go version, so editors flag features it doesn't have.
const goModFile = "module solution\n\ngo 1.13\n"

var goPackageLine = regexp.MustCompile(`(?m)^[ \t]*package[ \t]+\w+[ \t]*(//.*)?$`)

// AddGoPackage gives Go code a package clause: on its first line when that is empty (code that
// came back from the judge after StripGoPackage), otherwise above the code.
func AddGoPackage(code string) string {
	if _, _, ok := goPackageClause(code); ok {
		return code
	}
	if strings.HasPrefix(code, "\n") {
		return goPackage + code
	}
	return goPackage + "\n\n" + code
}

// StripGoPackage blanks the package clause, if the code has one before anything else.
func StripGoPackage(code string) string {
	start, end, ok := goPackageClause(code)
	if !ok {
		return code
	}
	return code[:start] + code[end:]
}

// goPackageClause finds the package line, if it's the first line that isn't blank or a
// // comment, and returns where it starts and ends in code.
func goPackageClause(code string) (start, end int, ok bool) {
	offset := 0
	for _, l := range strings.SplitAfter(code, "\n") {
		line := strings.TrimSuffix(l, "\n")
		t := strings.TrimSpace(line)
		if t != "" && !strings.HasPrefix(t, "//") {
			if goPackageLine.MatchString(line) {
				return offset, offset + len(line), true
			}
			return 0, 0, false
		}
		offset += len(l)
	}
	return 0, 0, false
}

// ErrNoFolder means neither the directory nor any parent holds a .thp.json.
var ErrNoFolder = errors.New("this isn't a problem folder: cd into one made by thp next or thp pull")

// Find looks for .thp.json in dir and then each parent, so commands work from subfolders too.
func Find(dir string) (*Folder, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	for {
		data, err := os.ReadFile(filepath.Join(dir, MetaFile))
		if err == nil {
			var m Meta
			if err := json.Unmarshal(data, &m); err != nil {
				return nil, fmt.Errorf("%s: %w", filepath.Join(dir, MetaFile), err)
			}
			if m.Slug == "" || m.Language == "" || m.File == "" {
				return nil, fmt.Errorf("%s is missing slug, language or file", filepath.Join(dir, MetaFile))
			}
			return &Folder{Dir: dir, Meta: m}, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, ErrNoFolder
		}
		dir = parent
	}
}

// ErrExists means the solution file is already there and Create wasn't told to overwrite it.
type ErrExists struct{ Path string }

func (e *ErrExists) Error() string {
	return fmt.Sprintf("%s already exists (use --force to replace it)", e.Path)
}

// Create writes dir/README.md, dir/<solution file> and dir/.thp.json for p.
// code is what goes in the solution file: the starter code or a previous attempt.
func Create(dir string, p *api.Problem, lang Language, code, host string, force bool) (*Folder, error) {
	solution := filepath.Join(dir, lang.File)
	if !force {
		if _, err := os.Stat(solution); err == nil {
			return nil, &ErrExists{Path: solution}
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}

	meta := Meta{Slug: p.Slug, Kind: p.Kind, Title: p.Title, Language: lang.ID, File: lang.File, URL: p.URL, Host: host}
	metaJSON, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return nil, err
	}
	if lang.ID == "go" {
		code = AddGoPackage(code)
	}
	files := map[string][]byte{
		"README.md": []byte(Readme(p, lang)),
		lang.File:   []byte(ensureNewline(code)),
		MetaFile:    append(metaJSON, '\n'),
	}
	if lang.ID == "go" {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); errors.Is(err, fs.ErrNotExist) {
			files["go.mod"] = []byte(goModFile)
		}
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			return nil, err
		}
	}
	return &Folder{Dir: dir, Meta: meta}, nil
}

// Readme renders the problem statement as Markdown.
func Readme(p *api.Problem, lang Language) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", p.Title)

	facts := []string{TitleCase(p.Difficulty)}
	if p.Kind == "bug-hunt" {
		facts = append(facts, "Bug hunt: the code has exactly one bug, find and fix it")
	}
	if p.Category != "" {
		facts = append(facts, p.Category)
	}
	if p.XP > 0 {
		facts = append(facts, fmt.Sprintf("+%d XP", p.XP))
	}
	fmt.Fprintf(&b, "%s · %s\n\n", strings.Join(facts, " · "), lang.Label)
	if len(p.Tags) > 0 {
		fmt.Fprintf(&b, "Tags: %s\n\n", strings.Join(p.Tags, ", "))
	}

	b.WriteString(strings.TrimSpace(p.Description))
	b.WriteString("\n")

	// The site's descriptions usually carry their own examples; only add them when they don't.
	if len(p.SampleTests) > 0 && !strings.Contains(strings.ToLower(p.Description), "example") {
		b.WriteString("\n## Examples\n")
		for i, t := range p.SampleTests {
			fmt.Fprintf(&b, "\n### Example %d\n\n```\n%s\n```\n\nExpected: `%s`\n", i+1, strings.TrimSpace(t.Input), t.ExpectedOutput)
			if t.Explanation != "" {
				fmt.Fprintf(&b, "\n%s\n", strings.TrimSpace(t.Explanation))
			}
		}
	}

	if len(p.HintsRevealed) > 0 {
		b.WriteString("\n## Hints you've opened\n")
		for i, h := range p.HintsRevealed {
			fmt.Fprintf(&b, "\n%d. %s\n", i+1, strings.TrimSpace(h))
		}
	}

	fmt.Fprintf(&b, "\n---\n\nEdit `%s`, then run `thp test` to check the examples and `thp submit` when it passes.\n", lang.File)
	if p.URL != "" {
		fmt.Fprintf(&b, "On the site: %s\n", p.URL)
	}
	return b.String()
}

// TitleCase capitalises the first letter: "easy" → "Easy".
func TitleCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func ensureNewline(s string) string {
	if strings.HasSuffix(s, "\n") {
		return s
	}
	return s + "\n"
}
