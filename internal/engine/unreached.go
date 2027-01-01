// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"cmp"
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// unreachedPackageLimit caps the packages the Unreached changes section runs
// with coverage (S965).
const unreachedPackageLimit = 3

// unreachedIntro opens the Unreached changes section (S965).
const unreachedIntro = "ork ran the tests this slice added or changed in each package that also holds a changed product file, with coverage, and lists the changed product lines none of them reaches. A new or changed test that returns early, before the branch it is named for, leaves that branch here. Older unchanged tests are not counted, including an older test that reaches a listed range by any path, not just a direct call (through another handler, for example), so a listed range may be covered elsewhere. ork also runs the slice's tests in packages that directly import a listed package, and a line says when they reach its range or part of it. A line names an older test of the package that calls the function holding the range; check that one of the slice's tests is meant to reach it. This list is advisory and never blocks the run. A range marked with the spec's Implement naming a symbol it holds is the spec's named path, so a test should reach it."

// coverBlock is one block of a Go coverage profile, by line (S965).
type coverBlock struct {
	from, to int
	reached  bool
}

// lineRange is a range of lines, from and to inclusive (S965).
type lineRange struct{ from, to int }

// parseCoverProfile reads a `go test -coverprofile` text and returns the
// blocks of each file under module, keyed by the slash path relative to the
// module root (S965). A block listed more than once is reached when any copy
// has a count above 0. Blocks are sorted by first line; a malformed line is
// skipped.
func parseCoverProfile(profile, module string) map[string][]coverBlock {
	type key struct {
		file     string
		from, to int
	}
	reached := make(map[key]bool)
	var order []key
	for _, line := range strings.Split(profile, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "mode:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 {
			continue
		}
		i := strings.LastIndex(fields[0], ":")
		if i < 0 {
			continue
		}
		file, ok := strings.CutPrefix(fields[0][:i], module+"/")
		if !ok {
			continue
		}
		start, end, ok := strings.Cut(fields[0][i+1:], ",")
		if !ok {
			continue
		}
		from, err1 := strconv.Atoi(strings.SplitN(start, ".", 2)[0])
		to, err2 := strconv.Atoi(strings.SplitN(end, ".", 2)[0])
		count, err3 := strconv.Atoi(fields[2])
		if err1 != nil || err2 != nil || err3 != nil {
			continue
		}
		k := key{file, from, to}
		was, seen := reached[k]
		if !seen {
			order = append(order, k)
		}
		reached[k] = was || count > 0
	}
	blocks := make(map[string][]coverBlock)
	for _, k := range order {
		blocks[k.file] = append(blocks[k.file], coverBlock{k.from, k.to, reached[k]})
	}
	for file := range blocks {
		slices.SortStableFunc(blocks[file], func(a, b coverBlock) int { return cmp.Compare(a.from, b.from) })
	}
	return blocks
}

// addedNewLines returns the new-side line numbers a `git diff -U0` text adds,
// sorted and unique (S965): c..c+d-1 for each `@@ -a[,b] +c[,d] @@` header,
// with d 1 when absent.
func addedNewLines(diff string) []int {
	var lines []int
	for _, line := range strings.Split(diff, "\n") {
		if !strings.HasPrefix(line, "@@ ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 || !strings.HasPrefix(fields[2], "+") {
			continue
		}
		startText, countText, hasCount := strings.Cut(strings.TrimPrefix(fields[2], "+"), ",")
		start, err := strconv.Atoi(startText)
		if err != nil {
			continue
		}
		count := 1
		if hasCount {
			if count, err = strconv.Atoi(countText); err != nil {
				continue
			}
		}
		for n := start; n < start+count; n++ {
			lines = append(lines, n)
		}
	}
	slices.Sort(lines)
	return slices.Compact(lines)
}

// allLineNumbers returns 1..N for a text of N lines, a final newline closing
// the last line (S965: an untracked file adds every line).
func allLineNumbers(text string) []int {
	n := strings.Count(text, "\n")
	if text != "" && !strings.HasSuffix(text, "\n") {
		n++
	}
	lines := make([]int, n)
	for i := range lines {
		lines[i] = i + 1
	}
	return lines
}

// unreachedRanges keeps each unreached block that holds an added line and
// merges kept blocks that overlap or touch (S965). blocks are sorted by from.
func unreachedRanges(blocks []coverBlock, added []int) []lineRange {
	var ranges []lineRange
	for _, b := range blocks {
		if b.reached || !slices.ContainsFunc(added, func(n int) bool { return b.from <= n && n <= b.to }) {
			continue
		}
		if last := len(ranges) - 1; last >= 0 && b.from <= ranges[last].to+1 {
			ranges[last].to = max(ranges[last].to, b.to)
			continue
		}
		ranges = append(ranges, lineRange{b.from, b.to})
	}
	return ranges
}

// specNamedTokenPattern is a pkg.Name token: a lowercase package word, a dot and
// an exported identifier (S1374).
var specNamedTokenPattern = regexp.MustCompile(`^[a-z][a-z0-9]*\.[A-Z][A-Za-z0-9_]*$`)

// specNamedTokens returns the backticked pkg.Name tokens of an Implement text, in
// source order, each once (S1374). A token outside backticks is not named.
func specNamedTokens(implement string) []string {
	var tokens []string
	// The odd fields of a split on backticks are the code spans.
	for i, span := range strings.Split(implement, "`") {
		if i%2 == 1 && specNamedTokenPattern.MatchString(span) && !slices.Contains(tokens, span) {
			tokens = append(tokens, span)
		}
	}
	return tokens
}

// specNamesInRange returns the tokens that occur in the worktree file's lines
// r.from to r.to, in the order given, or nil when the file cannot be read (S1374).
func specNamesInRange(worktree, file string, r lineRange, tokens []string) []string {
	data, err := os.ReadFile(filepath.Join(worktree, filepath.FromSlash(file)))
	if err != nil {
		return nil
	}
	lines := strings.Split(string(data), "\n")
	from, to := max(r.from, 1), min(r.to, len(lines))
	var names []string
	for _, tok := range tokens {
		for n := from; n <= to; n++ {
			if strings.Contains(lines[n-1], tok) {
				names = append(names, tok)
				break
			}
		}
	}
	return names
}

// unreachedChangesSection runs the tests the slice added or changed (S1416), in each package that
// also holds a changed product file, with coverage, and lists the changed
// product line ranges none of them reaches (S965). It also runs slice tests
// in packages that directly import a listed package and notes when they reach
// a listed range (S1779). It is reviewer-only and advisory: a failed run
// gives a Check incomplete line and never pauses the run. It returns nil when
// no package qualifies, so no `go test` runs. The profiles go to tmpDir, the
// role's process temp directory. implement is the slice's Implement text,
// which names the spec's main path (S1374).
func (e *Engine) unreachedChangesSection(ctx context.Context, rec runrec.Record, tmpDir string, change branchChangeResult, implement string) *BriefSection {
	const title = "Unreached changes"
	mergeBase := change.MergeBase
	if change.Err != nil || mergeBase == "" {
		return nil
	}
	products := make(map[string][]string)
	var testFiles []string
	for _, p := range change.Paths {
		if !strings.HasSuffix(p, ".go") || !filepath.IsLocal(p) {
			continue
		}
		if strings.HasSuffix(p, "_test.go") {
			testFiles = append(testFiles, p)
			continue
		}
		if dir := path.Dir(p); !slices.Contains(products[dir], p) {
			products[dir] = append(products[dir], p)
		}
	}
	slices.Sort(testFiles)
	testFiles = slices.Compact(testFiles)
	collect := func(dir string) []string {
		var names []string
		for _, p := range testFiles {
			if path.Dir(p) != dir {
				continue
			}
			// A file that declares no run test adds none, so its base is not read.
			if len(sliceTestNames(rec.Worktree, p, "", false)) == 0 {
				continue
			}
			source, err := e.gitRead(ctx, rec.Worktree, "show", mergeBase+":"+p)
			if err != nil && !notInBase(err) {
				continue
			}
			for _, name := range sliceTestNames(rec.Worktree, p, source, err == nil) {
				if !slices.Contains(names, name) {
					names = append(names, name)
				}
			}
		}
		return names
	}
	added := make(map[string][]string)
	for dir := range products {
		if names := collect(dir); len(names) > 0 {
			added[dir] = names
		}
	}
	var dirs []string
	for dir := range added {
		dirs = append(dirs, dir)
	}
	slices.Sort(dirs)
	if len(dirs) == 0 {
		return nil
	}
	var notes []string
	if len(dirs) > unreachedPackageLimit {
		notes = append(notes, fmt.Sprintf("%d more packages were not run (ork runs at most %d).", len(dirs)-unreachedPackageLimit, unreachedPackageLimit))
		dirs = dirs[:unreachedPackageLimit]
	}
	module := goModulePath(rec.Worktree)
	if module == "" {
		return &BriefSection{Title: title, Body: "Check incomplete: go.mod could not be read; trace it yourself."}
	}
	type entry struct {
		file, pkg string
		r         lineRange
		changed   []int
		// reindented reports that a `git diff -b` read without error added
		// no line inside r, so the changed lines were only re-indented or
		// re-spaced, not new (S1700).
		reindented bool
		kept       []coverBlock
	}
	var entries []entry
	var incomplete []string
	for k, dir := range dirs {
		files := slices.Sorted(slices.Values(products[dir]))
		pkg := packageArg(files[0])
		profile := filepath.Join(tmpDir, fmt.Sprintf("unreached-%d.out", k+1))
		_, err := clirun.Run(ctx, clirun.Call{
			Bin: e.d.goBin(),
			Args: []string{"-C", rec.Worktree, "test", "-count=1", "-run", "^(" + strings.Join(added[dir], "|") + ")$",
				"-covermode=set", "-coverprofile=" + profile, pkg},
			Timeout: baseOverlayTestTimeout,
		})
		var data []byte
		if err == nil {
			data, err = os.ReadFile(profile)
		}
		if err != nil {
			incomplete = append(incomplete, "Check incomplete for "+pkg+": the added or changed tests did not pass with coverage; trace it yourself.")
			continue
		}
		blocks := parseCoverProfile(string(data), module)
		for _, file := range files {
			diff, err := e.gitRead(ctx, rec.Worktree, "diff", "-U0", "--no-renames", mergeBase, "--", file)
			if err != nil {
				incomplete = append(incomplete, "Check incomplete for "+file+": its diff could not be read.")
				continue
			}
			added := addedNewLines(diff)
			if strings.TrimSpace(diff) == "" {
				// An untracked new file has no diff: every line of it is added,
				// as cliChangeFor reads it.
				b, err := clirun.ReadRegularFile(filepath.Join(rec.Worktree, filepath.FromSlash(file)))
				if err != nil {
					incomplete = append(incomplete, "Check incomplete for "+file+": its diff could not be read.")
					continue
				}
				added = allLineNumbers(string(b))
			}
			ranges := unreachedRanges(blocks[file], added)
			var bAdded []int
			bOK := false
			if strings.TrimSpace(diff) != "" && len(ranges) > 0 {
				if bDiff, err := e.gitRead(ctx, rec.Worktree, "diff", "-U0", "--no-renames", "-b", mergeBase, "--", file); err == nil {
					bAdded = addedNewLines(bDiff)
					bOK = true
				}
			}
			for _, r := range ranges {
				var changed []int
				for _, n := range added {
					if r.from <= n && n <= r.to {
						changed = append(changed, n)
					}
				}
				reindented := bOK
				for _, n := range bAdded {
					if r.from <= n && n <= r.to {
						reindented = false
						break
					}
				}
				var kept []coverBlock
				for _, b := range blocks[file] {
					if b.reached || b.from < r.from || b.to > r.to || !slices.ContainsFunc(added, func(n int) bool { return b.from <= n && n <= b.to }) {
						continue
					}
					kept = append(kept, b)
				}
				entries = append(entries, entry{file, pkg, r, changed, reindented, kept})
			}
		}
	}
	if len(entries) == 0 && len(incomplete) == 0 {
		return nil
	}
	slices.SortStableFunc(entries, func(a, b entry) int {
		return cmp.Or(cmp.Compare(a.file, b.file), cmp.Compare(a.r.from, b.r.from))
	})
	tokens := specNamedTokens(implement)
	leftOut := 0
	if len(entries) > baseOverlayLimit {
		leftOut = len(entries) - baseOverlayLimit
		entries = entries[:baseOverlayLimit]
	}
	// Importer runs (S1779): collect slice tests for test directories not
	// already collected, then run those in packages importing a listed one.
	allAdded := make(map[string][]string, len(added))
	for k, v := range added {
		allAdded[k] = v
	}
	seenDir := make(map[string]bool)
	for _, p := range testFiles {
		dir := path.Dir(p)
		if _, ok := allAdded[dir]; ok || seenDir[dir] {
			continue
		}
		seenDir[dir] = true
		if names := collect(dir); len(names) > 0 {
			allAdded[dir] = names
		}
	}
	needsImporters := false
	for dir := range allAdded {
		for _, en := range entries {
			if dir != path.Dir(en.file) {
				needsImporters = true
			}
		}
	}
	var importerIncomplete []string
	var importerOverflow string
	// profiles[pkg] holds the coverage profile of that importing package.
	profiles := make(map[string]map[string][]coverBlock)
	if needsImporters {
		importers, err := e.baseOverlayImporters(ctx, rec)
		if err != nil {
			importerIncomplete = append(importerIncomplete, "Check incomplete: go list failed, so tests in importing packages were not run.")
		} else {
			listed := make(map[string]bool)
			for _, en := range entries {
				listed[en.pkg] = true
			}
			type cand struct {
				pkg    string
				listed []string
				names  []string
			}
			var cands []cand
			for lp, imps := range importers {
				if !listed[lp] {
					continue
				}
				for _, imp := range imps {
					dir := strings.TrimPrefix(imp, "./")
					names, ok := allAdded[dir]
					if !ok {
						continue
					}
					var c *cand
					for i := range cands {
						if cands[i].pkg == imp {
							c = &cands[i]
						}
					}
					if c == nil {
						cands = append(cands, cand{pkg: imp, names: names})
						c = &cands[len(cands)-1]
					}
					if !slices.Contains(c.listed, lp) {
						c.listed = append(c.listed, lp)
					}
				}
			}
			slices.SortFunc(cands, func(a, b cand) int { return cmp.Compare(a.pkg, b.pkg) })
			for i := range cands {
				slices.Sort(cands[i].listed)
			}
			if len(cands) > unreachedPackageLimit {
				importerOverflow = fmt.Sprintf("%d more importing packages were not run (ork runs at most %d).", len(cands)-unreachedPackageLimit, unreachedPackageLimit)
				cands = cands[:unreachedPackageLimit]
			}
			for k, c := range cands {
				profile := filepath.Join(tmpDir, fmt.Sprintf("unreached-importer-%d.out", k+1))
				_, err := clirun.Run(ctx, clirun.Call{
					Bin: e.d.goBin(),
					Args: []string{"-C", rec.Worktree, "test", "-count=1", "-run", "^(" + strings.Join(c.names, "|") + ")$",
						"-covermode=set", "-coverpkg=" + strings.Join(c.listed, ","), "-coverprofile=" + profile, c.pkg},
					Timeout: baseOverlayTestTimeout,
				})
				var data []byte
				if err == nil {
					data, err = os.ReadFile(profile)
				}
				if err != nil {
					importerIncomplete = append(importerIncomplete, "Check incomplete for "+c.pkg+": its added or changed tests did not pass with coverage, so what they reach is unknown.")
					continue
				}
				profiles[c.pkg] = parseCoverProfile(string(data), module)
			}
		}
	}
	var body strings.Builder
	body.WriteString(unreachedIntro + "\n")
	for _, en := range entries {
		label := fmt.Sprintf("%s:%d", en.file, en.r.from)
		if en.r.to != en.r.from {
			label += fmt.Sprintf("-%d", en.r.to)
		}
		var parts []string
		if text := worktreeLine(rec.Worktree, en.file, en.r.from, 80); text != "" {
			parts = append(parts, "first line `"+text+"`")
		}
		if en.reindented {
			parts = append(parts, "changed lines only re-indented or re-spaced, not new")
		} else if note := changedNote(rec.Worktree, en.file, en.r, en.changed); note != "" {
			parts = append(parts, note)
		}
		for _, tok := range specNamesInRange(rec.Worktree, en.file, en.r, tokens) {
			parts = append(parts, "the spec's Implement names `"+tok+"`, which this range holds")
		}
		first := ""
		if len(parts) > 0 {
			first = " (" + strings.Join(parts, "; ") + ")"
		}
		ending := "."
		var reachers []string
		allReached := len(en.kept) > 0
		for _, b := range en.kept {
			hit := false
			for pkg, prof := range profiles {
				for _, pb := range prof[en.file] {
					if pb.reached && pb.from == b.from && pb.to == b.to {
						hit = true
						if !slices.Contains(reachers, pkg) {
							reachers = append(reachers, pkg)
						}
					}
				}
			}
			if !hit {
				allReached = false
			}
		}
		slices.Sort(reachers)
		if len(reachers) > 0 {
			subject, noun, verb, part := "a test", "package", "reaches it", "reaches part of it"
			if len(reachers) > 1 {
				subject, noun, verb, part = "tests", "packages", "reach it", "reach part of it"
			}
			if allReached {
				ending = fmt.Sprintf("; %s this slice added or changed in the importing %s %s %s", subject, noun, strings.Join(reachers, ", "), verb)
			} else {
				ending = fmt.Sprintf("; %s this slice added or changed in the importing %s %s %s", subject, noun, strings.Join(reachers, ", "), part)
			}
		}
		if test, fn := olderCaller(rec.Worktree, en.file, en.r.from, added[path.Dir(en.file)]); test != "" {
			if ending == "." {
				ending = fmt.Sprintf("; older test `%s` calls `%s`, so it may reach it.", test, fn)
			} else {
				ending += fmt.Sprintf("; older test `%s` calls `%s`, so it may reach it.", test, fn)
			}
		}
		if !strings.HasSuffix(ending, ".") {
			ending += "."
		}
		fmt.Fprintf(&body, "\n- `%s`%s: no test this slice added or changed in %s reaches it (older tests, by any path, are not counted)%s", label, first, en.pkg, ending)
	}
	if leftOut > 0 {
		fmt.Fprintf(&body, "\n\n%d more ranges were left out (ork lists at most %d).", leftOut, baseOverlayLimit)
	}
	for _, line := range append(incomplete, notes...) {
		body.WriteString("\n\n" + line)
	}
	for _, line := range importerIncomplete {
		body.WriteString("\n\n" + line)
	}
	if importerOverflow != "" {
		body.WriteString("\n\n" + importerOverflow)
	}
	return &BriefSection{Title: title, Body: body.String()}
}

// olderCaller finds the top-level function of the worktree product file whose
// span holds line, then the first run test of the same directory's _test.go
// files, in file then source order, that is not among sliceTests and whose body
// calls or selects that name (S1741). It returns the test and the function name,
// or "" for both when the file does not parse, no function holds the line, or no
// such test exists. A method counts by its name.
func olderCaller(worktree, file string, line int, sliceTests []string) (test, fn string) {
	if !filepath.IsLocal(file) {
		return "", ""
	}
	source, err := os.ReadFile(filepath.Join(worktree, filepath.FromSlash(file)))
	if err != nil {
		return "", ""
	}
	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, file, source, 0)
	if err != nil {
		return "", ""
	}
	for _, decl := range parsed.Decls {
		if d, ok := decl.(*ast.FuncDecl); ok && fset.Position(d.Pos()).Line <= line && line <= fset.Position(d.End()).Line {
			fn = d.Name.Name
			break
		}
	}
	if fn == "" {
		return "", ""
	}
	entries, err := os.ReadDir(filepath.Join(worktree, filepath.FromSlash(path.Dir(file))))
	if err != nil {
		return "", ""
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, "_test.go") {
			continue
		}
		testSource, err := os.ReadFile(filepath.Join(worktree, filepath.FromSlash(path.Dir(file)), name))
		if err != nil {
			continue
		}
		testFset := token.NewFileSet()
		testParsed, err := parser.ParseFile(testFset, name, testSource, 0)
		if err != nil {
			continue
		}
		for _, decl := range testParsed.Decls {
			d, ok := decl.(*ast.FuncDecl)
			if !ok || !isRunTest(d) || d.Body == nil || slices.Contains(sliceTests, d.Name.Name) {
				continue
			}
			found := false
			ast.Inspect(d.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return !found
				}
				switch f := call.Fun.(type) {
				case *ast.Ident:
					found = found || f.Name == fn
				case *ast.SelectorExpr:
					found = found || f.Sel.Name == fn
				}
				return !found
			})
			if found {
				return d.Name.Name, fn
			}
		}
	}
	return "", ""
}

// sliceTestNames lists, in source order, the run tests of the worktree file
// that the base does not declare or whose declaration text differs from the
// base's (S1416). The text runs from the func keyword to the closing brace, so a
// doc comment change does not count. With baseKnown false, or a base that does
// not parse, every run test is listed, as addedTestNames does. Unreadable or
// invalid worktree source gives nil.
func sliceTestNames(worktree, file, baseSource string, baseKnown bool) []string {
	if !filepath.IsLocal(file) {
		return nil
	}
	source, err := os.ReadFile(filepath.Join(worktree, filepath.FromSlash(file)))
	if err != nil {
		return nil
	}
	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, file, source, 0)
	if err != nil {
		return nil
	}
	baseText := make(map[string]string)
	if baseKnown {
		baseFset := token.NewFileSet()
		if base, err := parser.ParseFile(baseFset, file, baseSource, 0); err == nil {
			for _, decl := range base.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok && isRunTest(fn) {
					baseText[fn.Name.Name] = baseSource[baseFset.Position(fn.Pos()).Offset:baseFset.Position(fn.End()).Offset]
				}
			}
		}
	}
	var names []string
	for _, decl := range parsed.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || !isRunTest(fn) {
			continue
		}
		text := string(source[fset.Position(fn.Pos()).Offset:fset.Position(fn.End()).Offset])
		if was, declared := baseText[fn.Name.Name]; !declared || was != text {
			names = append(names, fn.Name.Name)
		}
	}
	return names
}

// goModulePath returns the module path of the worktree's go.mod, or "" when
// it cannot be read or has no module line (S965).
func goModulePath(worktree string) string {
	data, err := os.ReadFile(filepath.Join(worktree, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "module" {
			return strings.Trim(fields[1], "\"`")
		}
	}
	return ""
}

// worktreeLine returns line n of the worktree file, trimmed, cut to limit
// runes, with backticks replaced by ', or "" when it cannot be read (S965).
func worktreeLine(worktree, file string, n, limit int) string {
	data, err := os.ReadFile(filepath.Join(worktree, filepath.FromSlash(file)))
	if err != nil {
		return ""
	}
	lines := strings.Split(string(data), "\n")
	if n < 1 || n > len(lines) {
		return ""
	}
	text := strings.TrimSpace(lines[n-1])
	if runes := []rune(text); len(runes) > limit {
		text = string(runes[:limit])
	}
	return strings.ReplaceAll(text, "`", "'")
}

// changedNote names the changed lines inside a range wider than them (S1828).
// It returns "" when every line of the range changed. One changed line is named
// with its text when the worktree file has it; the quote is cut to 200 runes,
// longer than the first line's 80, so a late call argument shows (S1838). More
// are listed, five at most, then a count of the rest.
func changedNote(worktree, file string, r lineRange, changed []int) string {
	if len(changed) == r.to-r.from+1 {
		return ""
	}
	if len(changed) == 1 {
		note := fmt.Sprintf("changed line %d", changed[0])
		if text := worktreeLine(worktree, file, changed[0], 200); text != "" {
			note += " `" + text + "`"
		}
		return note
	}
	const listed = 5
	nums := make([]string, 0, listed)
	for _, n := range changed[:min(len(changed), listed)] {
		nums = append(nums, strconv.Itoa(n))
	}
	note := "changed lines " + strings.Join(nums, ", ")
	if more := len(changed) - listed; more > 0 {
		note += fmt.Sprintf(" and %d more", more)
	}
	return note
}
