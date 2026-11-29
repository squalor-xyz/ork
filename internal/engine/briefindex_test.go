// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/roles"
)

// rolePromptTexts returns every prompt text a brief can embed: each role
// prompt, the carve prompt, and the two local-model prompts.
func rolePromptTexts(t *testing.T) []string {
	t.Helper()
	var texts []string
	for _, name := range roles.Names() {
		p, err := roles.Prompt(name)
		if err != nil {
			t.Fatal(err)
		}
		texts = append(texts, p)
	}
	texts = append(texts, roles.CarvePrompt(), roles.LocalSystemPrompt())
	local, err := roles.LocalImplementerPrompt()
	if err != nil {
		t.Fatal(err)
	}
	return append(texts, local)
}

// indexHeadingFindings reports each strings.Index call in f whose second
// argument is a heading literal that a prompt text also contains, as
// "LINE: LITERAL" with the literal quoted. A brief is the role prompt followed
// by the project text, so Index on such a heading can return an offset in the
// prompt and make a heading-order check pass whatever the brief section does
// (S660). A heading literal starts with "## " after any leading newlines;
// an anchored literal such as "\n## Done when\n" is flagged only when a prompt
// holds that whole text.
//
// Limits: it matches the identifier strings (no import alias), only Index (not
// LastIndex or Contains) and only a string-literal second argument.
func indexHeadingFindings(fset *token.FileSet, f *ast.File, prompts []string) []string {
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 2 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Index" {
			return true
		}
		if pkg, ok := sel.X.(*ast.Ident); !ok || pkg.Name != "strings" {
			return true
		}
		lit, ok := call.Args[1].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		s, err := strconv.Unquote(lit.Value)
		if err != nil || !strings.HasPrefix(strings.TrimLeft(s, "\n"), "## ") {
			return true
		}
		for _, p := range prompts {
			if strings.Contains(p, s) {
				out = append(out, strconv.Itoa(fset.Position(call.Pos()).Line)+": "+strconv.Quote(s))
				break
			}
		}
		return true
	})
	return out
}

func checkIndexSnippet(t *testing.T, src string, prompts []string) []string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "snippet.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse snippet: %v", err)
	}
	return indexHeadingFindings(fset, f, prompts)
}

func TestBriefIndexLintFlagsAHeadingThePromptContains(t *testing.T) {
	got := checkIndexSnippet(t, `package p

import "strings"

func f(got string) int {
	return strings.Index(got, "## Done when")
}
`, []string{"Use the brief's `## Done when` section as the checklist."})
	want := []string{`6: "## Done when"`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("findings = %q, want %q", got, want)
	}
}

func TestBriefIndexLintFlagsAnAnchoredHeadingAtALineStart(t *testing.T) {
	got := checkIndexSnippet(t, `package p

import "strings"

func f(got string) int {
	return strings.Index(got, "\n## Report\n")
}
`, []string{"Write it.\n## Report\nbody\n"})
	want := []string{`6: "\n## Report\n"`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("findings = %q, want %q", got, want)
	}
}

func TestBriefIndexLintAcceptsAnAnchoredHeadingTheProseOnlyMentions(t *testing.T) {
	got := checkIndexSnippet(t, `package p

import "strings"

func f(got string) int {
	return strings.Index(got, "\n## Done when\n")
}
`, []string{"Use the brief's `## Done when` section as the checklist."})
	if len(got) != 0 {
		t.Fatalf("findings = %q, want none", got)
	}
}

func TestBriefIndexLintFlagsEachIndexInOneStatement(t *testing.T) {
	got := checkIndexSnippet(t, `package p

import "strings"

func f(got string) bool {
	if files, resumed := strings.Index(got, "## A"), strings.Index(got, "## B"); files < resumed {
		return true
	}
	return strings.Index(got[strings.Index(got, "## A"):], "## B") > 0
}
`, []string{"see ## A and ## B in the text", "also ## A here", "and ## B here"})
	want := []string{`6: "## A"`, `6: "## B"`, `9: "## B"`, `9: "## A"`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("findings = %q, want %q", got, want)
	}
}

func TestBriefIndexLintIgnoresOtherCalls(t *testing.T) {
	got := checkIndexSnippet(t, `package p

import "strings"

type finder struct{}

func (finder) Index(s, sub string) int { return 0 }

func f(got string, heading string, x finder) {
	_ = strings.Index(got, "## Missing")
	_ = strings.Index(got, "Likely duplicates")
	_ = strings.Index(got, heading)
	_ = strings.Contains(got, "## Done when")
	_ = strings.LastIndex(got, "## Done when")
	_ = x.Index(got, "## Done when")
	_ = strings.Index(got)
}
`, []string{"Likely duplicates\nUse the brief's `## Done when` section.\n"})
	if len(got) != 0 {
		t.Fatalf("findings = %q, want none", got)
	}
}

func TestEngineTestsDoNotIndexAPromptHeading(t *testing.T) {
	files, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no test files found in the package directory")
	}
	prompts := rolePromptTexts(t)
	if want := len(roles.Names()) + 3; len(prompts) < want {
		t.Fatalf("loaded %d prompt texts, want at least %d", len(prompts), want)
	}
	for _, name := range files {
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, finding := range indexHeadingFindings(fset, f, prompts) {
			t.Errorf("%s:%s: strings.Index on a heading that a role prompt also contains; match the heading at a line start with a newline anchor the prompt text lacks, or search the brief after the \"\\n# Brief\\n\" marker", name, finding)
		}
	}
}
