// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var replySequenceTool = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

type replySequenceCommand struct {
	tool  string
	words []string
}

const addedCallsMarker = "Added calls:"

// replySequenceCommands extracts distinct command words from Implement
// (S1075, S1077), omitting checkout arguments and uppercase placeholders
// (S1124: a span with an -update argument is a golden rewrite and is skipped).
// A go test or go vet span is a check the implementer runs by hand, so it is
// skipped (S1254). An error-message prefix such as `slicer note in NAME` is
// skipped (S1970, adj 1661): an `in` at field index 2 or later followed by a
// placeholder. An `Added calls:` line in Implement (adj 1445) lists the
// commands that count: its backticked spans are used alone, with no skips,
// `none` yields no commands, and a line without backticks or `none` falls
// back to every span of Implement.
func replySequenceCommands(raw string) []replySequenceCommand {
	body := ImplementBody(raw)
	spans := backticked.FindAllStringSubmatch(body, -1)
	declared := false
	for _, line := range strings.Split(body, "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), addedCallsMarker)
		if !ok {
			continue
		}
		if lineSpans := backticked.FindAllStringSubmatch(line, -1); len(lineSpans) > 0 {
			spans, declared = lineSpans, true
		} else if strings.TrimSuffix(strings.TrimSpace(rest), ".") == "none" {
			return nil
		}
		break
	}
	var commands []replySequenceCommand
	seen := map[string]bool{}
	for _, span := range spans {
		fields := strings.Fields(span[1])
		if len(fields) < 2 || !replySequenceTool.MatchString(fields[0]) {
			continue
		}
		if !declared && slices.ContainsFunc(fields, func(f string) bool { return f == "-update" || strings.HasPrefix(f, "-update=") }) {
			continue
		}
		if !declared && isErrorPrefix(fields) {
			continue
		}
		if !declared && fields[0] == "go" {
			rest := fields[1:]
			if len(rest) >= 2 && rest[0] == "-C" {
				rest = rest[2:]
			}
			if len(rest) > 0 && (rest[0] == "test" || rest[0] == "vet") {
				continue
			}
		}
		var words []string
		for i := 1; i < len(fields); i++ {
			if fields[i] == "-C" {
				i++
				continue
			}
			if strings.ContainsAny(fields[i], "abcdefghijklmnopqrstuvwxyz") {
				words = append(words, fields[i])
			}
		}
		key := fields[0] + " " + strings.Join(words, " ")
		if len(words) > 0 && !seen[key] {
			commands = append(commands, replySequenceCommand{fields[0], words})
			seen[key] = true
		}
	}
	return commands
}

// isErrorPrefix reports whether fields have an `in` at index 2 or later
// followed by a placeholder (S1970, adj 1661).
func isErrorPrefix(fields []string) bool {
	for i := 2; i+1 < len(fields); i++ {
		if fields[i] == "in" && isPlaceholder(fields[i+1]) {
			return true
		}
	}
	return false
}

func isPlaceholder(f string) bool {
	if strings.HasPrefix(f, "%") {
		return true
	}
	upper, lower := false, false
	for _, r := range f {
		switch {
		case r >= 'A' && r <= 'Z':
			upper = true
		case r >= 'a' && r <= 'z':
			lower = true
		}
	}
	return upper && !lower
}

// replySequenceHelper is a route with a fixed Seq in a helper function, one
// whose name does not start with Test (S1272).
type replySequenceHelper struct {
	name, file, tool, argv, words string
	line                          int
}

// replySequenceFile is a _test.go file in a directory that Files names (S1272).
type replySequenceFile struct {
	path string
	data []byte
}

// replySequenceUse is one advisory line for an unlisted test file that calls a
// helper by name (S1272).
type replySequenceUse struct {
	path, text string
}

// replySequenceFindings lists unlisted test routes with fixed replies for
// commands named by Implement (S1075, S1077), limited to the commands on an
// `Added calls:` line in Implement when one declares them (adj 1445). Files, directories and literals
// retain sorted path order and source order. Unparsable tests are skipped.
// After those, it lists each unlisted test file in a helper's directory that
// calls the helper by name (S1272). It returns nil when Files lists no
// non-test Go file, so a test-only slice lists no reply sequences (S1460,
// adj 1439).
func replySequenceFindings(root, raw string) []string {
	commands := replySequenceCommands(raw)
	if len(commands) == 0 {
		return nil
	}
	listed, directories := goFilesScope(raw)
	hasProduct := false
	for path := range listed {
		if !strings.HasSuffix(path, "_test.go") {
			hasProduct = true
			break
		}
	}
	if !hasProduct {
		return nil
	}
	var findings []string
	var helpers []replySequenceHelper
	var unlisted []replySequenceFile
	for _, dir := range directories {
		entries, err := os.ReadDir(filepath.Join(root, dir))
		if err != nil {
			continue
		}
		for _, entry := range entries {
			path := filepath.Join(dir, entry.Name())
			if entry.IsDir() || !strings.HasSuffix(path, "_test.go") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(root, path))
			if err != nil {
				continue
			}
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, filepath.Join(root, path), data, 0)
			if err != nil {
				continue
			}
			if !listed[path] {
				unlisted = append(unlisted, replySequenceFile{path, data})
			}
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					continue
				}
				helper := !strings.HasPrefix(fn.Name.Name, "Test")
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					lit, ok := n.(*ast.CompositeLit)
					if !ok {
						return true
					}
					fields := map[string]ast.Expr{}
					for _, elt := range lit.Elts {
						if kv, ok := elt.(*ast.KeyValueExpr); ok {
							if key, ok := kv.Key.(*ast.Ident); ok {
								fields[key.Name] = kv.Value
							}
						}
					}
					args, ok := fields["Args"].(*ast.CompositeLit)
					if !ok || fields["Seq"] == nil {
						return true
					}
					tool := replySequenceString(fields["Tool"])
					var words, argv []string
					for _, elt := range args.Elts {
						argv = append(argv, replySequenceArg(elt))
					}
					for i := 0; i < len(args.Elts); i++ {
						if replySequenceString(args.Elts[i]) == "-C" {
							i++
							continue
						}
						if str, ok := args.Elts[i].(*ast.BasicLit); ok && str.Kind == token.STRING {
							words = append(words, replySequenceString(str))
						}
					}
					prefix, _ := fields["Prefix"].(*ast.Ident)
					for _, command := range commands {
						if tool != command.tool {
							continue
						}
						match := replySequenceInOrder(command.words, words)
						if prefix != nil && prefix.Name == "true" {
							// S1089: require leading arguments, as clitest.matches does.
							match = len(words) > 0 && len(words) <= len(command.words) && slices.Equal(words, command.words[:len(words)])
						}
						if match {
							if helper {
								helpers = append(helpers, replySequenceHelper{name: fn.Name.Name, file: path, line: fset.Position(lit.Pos()).Line, tool: tool, argv: strings.Join(argv, " "), words: strings.Join(command.words, " ")})
							}
							if listed[path] {
								break
							}
							prefixText := ""
							if prefix != nil && prefix.Name == "true" {
								prefixText = " (Prefix, so it matches any call that starts with those words)"
							}
							findings = append(findings, fmt.Sprintf("- `%s:%d` (`%s`) routes `%s %s`%s with a fixed sequence of replies (Seq); it answers `%s %s` that Implement names, so one more call to that command shifts the reply each later call gets.", filepath.ToSlash(path), fset.Position(lit.Pos()).Line, fn.Name.Name, tool, strings.Join(argv, " "), prefixText, tool, strings.Join(command.words, " ")))
							break
						}
					}
					return true
				})
			}
		}
	}
	var uses []replySequenceUse
	seen := map[string]bool{}
	for _, h := range helpers {
		re := regexp.MustCompile(`\b` + regexp.QuoteMeta(h.name) + `\b`)
		for _, file := range unlisted {
			if filepath.Dir(file.path) != filepath.Dir(h.file) || file.path == h.file || !re.Match(file.data) {
				continue
			}
			key := file.path + "\x00" + h.name
			if seen[key] {
				continue
			}
			seen[key] = true
			uses = append(uses, replySequenceUse{file.path, fmt.Sprintf("- `%s` calls `%s` (`%s:%d`), which routes `%s %s` with a fixed sequence of replies (Seq); it answers `%s %s` that Implement names, so one more call to that command shifts the reply each later call gets.", filepath.ToSlash(file.path), h.name, filepath.ToSlash(h.file), h.line, h.tool, h.argv, h.tool, h.words)})
		}
	}
	slices.SortStableFunc(uses, func(a, b replySequenceUse) int { return strings.Compare(a.path, b.path) })
	for _, use := range uses {
		findings = append(findings, use.text)
	}
	return findings
}

// goFilesScope gives the Go paths that Files lists, cleaned, and the sorted
// directories of those paths (S1075, S1158).
func goFilesScope(raw string) (map[string]bool, []string) {
	listed, dirs := map[string]bool{}, map[string]bool{}
	for _, line := range strings.Split(sliceChecklistSections(raw)["Files"], "\n") {
		if m := filesLine.FindStringSubmatch(line); m != nil {
			path := lineAnchor.ReplaceAllString(m[1], "")
			if !filepath.IsLocal(path) || filepath.Ext(path) != ".go" {
				continue
			}
			path = filepath.Clean(path)
			listed[path], dirs[filepath.Dir(path)] = true, true
		}
	}
	var directories []string
	for dir := range dirs {
		directories = append(directories, dir)
	}
	slices.Sort(directories)
	return listed, directories
}

func replySequenceString(expr ast.Expr) string {
	if lit, ok := expr.(*ast.BasicLit); ok && lit.Kind == token.STRING {
		s, _ := strconv.Unquote(lit.Value)
		return s
	}
	return ""
}

// replySequenceArg gives one argv element's text: a string literal's value, an
// identifier's name, or "..." for any other expression (S1141).
func replySequenceArg(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.BasicLit:
		if e.Kind == token.STRING {
			return replySequenceString(e)
		}
	case *ast.Ident:
		return e.Name
	}
	return "..."
}

func replySequenceInOrder(needle, words []string) bool {
	i := 0
	for _, word := range words {
		if i < len(needle) && needle[i] == word {
			i++
		}
	}
	return i == len(needle)
}

// replySequenceSection formats the advisory spec-check findings by slice id
// (S1075, S1077). An empty set produces no section.
func replySequenceSection(findings map[string][]string) *BriefSection {
	var ids []string
	for id, list := range findings {
		if len(list) > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	slices.Sort(ids)
	var b strings.Builder
	for _, id := range ids {
		for _, finding := range findings[id] {
			b.WriteString("- " + id + ": " + strings.TrimPrefix(finding, "- ") + "\n")
		}
	}
	b.WriteString("\nThese test routes answer a command that the slice's Implement names with a fixed sequence of replies, so a slice that adds a call to that command shifts the replies and can turn the tests red. For each line above where the slice adds such a call, write a Finding: line after the slice's Ready: add the test file to Files and say in Implement how its replies change. Before you write a Finding for a line, confirm that the listed test can reach the new call at all: a test whose worktree lacks what it needs (for example no go.mod in its harness, or no test files on disk) stops before the call, so write no Finding for it. This list is advisory.")
	return &BriefSection{Title: "Command reply sequences", Body: b.String()}
}
