package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/the-happy-programmer/thp-cli/internal/api"
)

const starter = "func checkIfExist(arr []int) bool {\n    \n}\n"

func TestGoPackageRoundTrip(t *testing.T) {
	local := AddGoPackage(starter)
	if !strings.HasPrefix(local, "package solution\n\nfunc checkIfExist") {
		t.Fatalf("AddGoPackage = %q", local)
	}
	sent := StripGoPackage(local)
	if strings.Contains(sent, "package") {
		t.Fatalf("StripGoPackage left the clause: %q", sent)
	}
	// Every line stays where it was, so the judge's line numbers match the file.
	if a, b := strings.Split(local, "\n"), strings.Split(sent, "\n"); len(a) != len(b) || a[2] != b[2] {
		t.Errorf("lines moved:\n%q\n%q", local, sent)
	}
	// Code that came back from the judge gets its clause back on the same line.
	if again := AddGoPackage(sent); again != local {
		t.Errorf("AddGoPackage(stripped) = %q, want %q", again, local)
	}
}

func TestGoPackageEdges(t *testing.T) {
	// Already has one (any name), possibly under a comment: left alone.
	for _, code := range []string{"package main\n\nfunc f() {}\n", "// Solution.\npackage foo\n\nfunc f() {}\n"} {
		if got := AddGoPackage(code); got != code {
			t.Errorf("AddGoPackage(%q) = %q", code, got)
		}
	}
	// A comment that mentions a package isn't the clause.
	code := "// package foo is old\npackage solution\n\nfunc f() {}\n"
	if got := StripGoPackage(code); got != "// package foo is old\n\n\nfunc f() {}\n" {
		t.Errorf("StripGoPackage = %q", got)
	}
	// "package" further down (in a string, say) is not touched.
	code = "func f() string { return \"x\" }\npackage solution\n"
	if got := StripGoPackage(code); got != code {
		t.Errorf("StripGoPackage touched a later line: %q", got)
	}
}

func TestCreateGoFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a-number")
	p := &api.Problem{ProblemSummary: api.ProblemSummary{Slug: "a-number", Title: "A Number", Difficulty: "easy"}, StarterCode: starter}
	lang, _ := LookupLanguage("go")
	f, err := Create(dir, p, lang, starter, "localhost:3000", false)
	if err != nil {
		t.Fatal(err)
	}
	mod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil || !strings.Contains(string(mod), "module solution") {
		t.Errorf("go.mod = %q, %v", mod, err)
	}
	local, _ := os.ReadFile(f.SolutionPath())
	if !strings.HasPrefix(string(local), "package solution\n") {
		t.Errorf("solution.go = %q", local)
	}
	sent, err := f.ReadSolution()
	if err != nil || strings.Contains(sent, "package") {
		t.Errorf("ReadSolution = %q, %v", sent, err)
	}

	// Other languages get neither.
	py, _ := LookupLanguage("python")
	pdir := filepath.Join(t.TempDir(), "p")
	if _, err := Create(pdir, p, py, "def f():\n    pass\n", "h", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(pdir, "go.mod")); err == nil {
		t.Error("python folder got a go.mod")
	}
}
