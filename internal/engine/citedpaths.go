// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/squalor-xyz/ork/internal/codemap"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// runCitedPaths reads the slice from the project root and returns it with the
// cited paths a Claude role may read (adj 1029, roles.cited-reference-paths). It
// reads the main checkout, not the worktree: a role's own `slicer edit` on its
// branch must not widen its grant. A cited path that does not exist is an error.
func runCitedPaths(ctx context.Context, slicer slicercli.Client, projectRoot, item, worktree, storeRoot string) (raw []byte, granted []string, err error) {
	raw, err = slicer.ShowRaw(ctx, projectRoot, item)
	if err != nil {
		return nil, nil, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, nil, err
	}
	granted, missing := citedPaths(raw, projectRoot, worktree, home, storeRoot)
	if len(missing) > 0 {
		return nil, nil, fmt.Errorf("slice %s cites paths that do not exist: %s; fix the slice text or create them (adj 1029)", item, strings.Join(missing, ", "))
	}
	return raw, granted, nil
}

// systemDirs are never granted, and neither is anything in them (adj 1036,
// roles.cited-system-paths).
var systemDirs = []string{"/etc", "/dev", "/proc", "/sys", "/usr", "/bin", "/sbin", "/run", "/boot", "/root", "/System", "/Library"}

// tempDirRoots are refused the same way, except under the temp dir, which macOS
// keeps in one of them. A test adds a dir of its own.
var tempDirRoots = []string{"/var", "/private"}

// systemPath reports a path that adj 1036 refuses.
func systemPath(path, tempDir string) bool {
	holds := func(dir string) bool { return pathUnder(dir, path) }
	return slices.ContainsFunc(systemDirs, holds) || slices.ContainsFunc(tempDirRoots, holds) && !holds(tempDir)
}

// CheckCitedPaths fails when the item's slice, read from the project root, cites
// a path that does not exist (adj 1029). A launch runs it before the run record
// exists, and a sliver chain runs it for every sliver before its first run.
func CheckCitedPaths(ctx context.Context, d Deps, projectRoot, item, worktree string) error {
	_, _, err := runCitedPaths(ctx, d.Slicer, projectRoot, item, worktree, filepath.Dir(d.Store.Dir))
	return err
}

// missingCitedPaths returns one finding line for each path a slice cites that
// makes its launch refuse the slice (adj 1029). It takes the same citedPaths
// with the slice's launch worktree and the run store root as CheckCitedPaths, so
// it skips the paths a launch skips. A missing path does not stop the spec check
// itself (S2074).
func missingCitedPaths(raw []byte, projectRoot, worktree, storeRoot string) ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	_, missing := citedPaths(raw, projectRoot, worktree, home, storeRoot)
	findings := make([]string, 0, len(missing))
	for _, path := range missing {
		findings = append(findings, fmt.Sprintf("- `%s` is cited and does not exist.", path))
	}
	return findings, nil
}

// missingCitedSection is the spec-check brief's Cited paths that do not exist
// section: one line per finding, by slice id. It is nil when no slice has a
// finding.
func missingCitedSection(findings map[string][]string) *BriefSection {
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
	b.WriteString("\nA launch refuses a slice that cites any of these paths (adj 1029). For each path above, write a Finding: line after the slice's Ready with one fix: correct the path, create the file it names, mark a file the slice creates as (new) on its Files line, or remove the citation.")
	return &BriefSection{Title: "Cited paths that do not exist", Body: b.String()}
}

// roleCitedPaths returns the sorted union, each path once, of the paths outside
// projectRoot that the given slices cite (adj 1029, adj 1240). The spec check,
// spec draft and carve roles read slices from the project checkout, so the
// project root is also their worktree. It ignores the missing list: these roles
// do not fail on a missing path, though a launch still does (adj 1029).
func roleCitedPaths(raws [][]byte, projectRoot string, d Deps) ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	var all []string
	for _, raw := range raws {
		granted, _ := citedPaths(raw, projectRoot, projectRoot, home, filepath.Dir(d.Store.Dir))
		all = append(all, granted...)
	}
	slices.Sort(all)
	return slices.Compact(all), nil
}

// roleCitedGrant returns the cited set of one role row (adj 1029, adj 1079). A
// Claude row gets the granted paths as its read-only grant. Any other vendor
// gets a copy of each granted file in tempDir, and no grant.
func roleCitedGrant(vendor string, granted []string, tempDir string) (cited []string, copies []citedCopy, err error) {
	if claudeVendor(vendor) {
		return granted, nil, nil
	}
	copies, err = stageCitedCopies(tempDir, granted)
	return nil, copies, err
}

// claudeVendor reports a vendor that gets the cited grant (adj 1029).
func claudeVendor(vendor string) bool { return vendor == "claude" || vendor == "claude-local" }

// implementedBy is the vendor of the newest implementer or part round, or empty
// when none has run.
func implementedBy(rec runrec.Record) string {
	for _, role := range slices.Backward(rec.Roles) {
		if role.Role == RoleImplementer || role.Role == RolePart {
			return role.Vendor
		}
	}
	return ""
}

// goStringPath is a word that holds a double-quoted path, with both quotes in
// the word (adj 1148).
var goStringPath = regexp.MustCompile(`"(?:/|\.\./)[^"\s]*"`)

// citedText is a text a slice cites from. prose marks the Why's words outside
// backticks (S1637).
type citedText struct {
	text  string
	prose bool
}

// citedPaths returns the paths outside the worktree that a slice cites (adj
// 1029). It reads every backticked span of every section, every Check row
// command and the words of the Why outside backticks (S1637). A word is cited
// when it, or the value of a NAME=VALUE word, starts with / or ../, which is
// resolved against projectRoot. A path in the worktree or under the project's
// .scratch has its own grant (S1054). A refused path (see refusedPath) is neither
// granted nor reported. A path that does not exist goes to missing. A missing
// path inside a Go string literal (a double-quoted word) is skipped, so a
// test-case fixture path does not refuse the slice (adj 1148). A missing rooted
// word whose first element is absent at the filesystem root, or a path that a
// Files line marks (new) right after the path, is skipped too (S1904). A missing path named in the
// Why's prose is skipped as well, so prose cannot refuse the slice (S1637). A
// ../ word whose first name outside the project does not exist is also skipped,
// as in an example such as ../x, while a missing file in an existing sibling
// repository is still reported (S2231, adj 1498). Both
// lists are sorted and hold each path once.
func citedPaths(raw []byte, projectRoot, worktree, home, storeRoot string) (granted, missing []string) {
	sections := sliceChecklistSections(string(raw))
	var texts []citedText
	for _, body := range sections {
		for _, span := range backticked.FindAllStringSubmatch(body, -1) {
			texts = append(texts, citedText{text: span[1]})
		}
	}
	for _, row := range sliceChecks(string(raw), worktree, worktree) {
		texts = append(texts, citedText{text: row.command})
	}
	// Each line of the Why, with its backticked spans cut out, so a `//` ends
	// only its own line.
	for _, line := range strings.Split(backticked.ReplaceAllString(sections["Why"], " "), "\n") {
		texts = append(texts, citedText{text: line, prose: true})
	}
	newFiles := newFileWords(sections["Files"], projectRoot)
	// A symlink's target is judged against the resolved roots (grantRoots.refuses).
	roots := grantRoots{home: home, project: projectRoot, store: storeRoot, temp: os.TempDir()}
	resolved := roots.resolved()
	seen := map[string]bool{}
	for _, cited := range texts {
		for _, word := range strings.Fields(cited.text) {
			if strings.HasPrefix(word, "//") {
				break // a comment: the rest of the line is prose
			}
			path, rooted, ok := citedWord(word, projectRoot)
			if !ok || seen[path] {
				continue
			}
			if pathUnder(worktree, path) || pathUnder(filepath.Join(projectRoot, ".scratch"), path) {
				continue
			}
			info, err := os.Stat(path)
			if err != nil && goStringPath.MatchString(word) {
				continue // adj 1148: not marked seen, so an unquoted use is still checked
			}
			if err != nil && (rooted && absentAtRoot(path) || !rooted && absentSibling(path, projectRoot) || newFiles[path] || cited.prose) {
				continue // S1904, S1637, S2231: neither granted nor missing; not marked seen either
			}
			seen[path] = true
			file := err == nil && !info.IsDir()
			if roots.refuses(path, file, resolved) {
				continue
			}
			if err != nil {
				missing = append(missing, path)
			} else {
				granted = append(granted, path)
			}
		}
	}
	slices.Sort(granted)
	slices.Sort(missing)
	return granted, missing
}

// citedWord is the clean absolute path a word of a slice names, without a :N or
// :N-M anchor. A word with a pattern or variable character names none. rooted
// reports that the word itself starts with a slash, not ../ (S1904).
func citedWord(word, projectRoot string) (path string, rooted, ok bool) {
	word = strings.TrimRight(strings.TrimLeft(word, `"'`), `"'.,;:)`)
	if envAssignment.MatchString(word) {
		_, value, _ := strings.Cut(word, "=")
		word = strings.TrimLeft(value, `"'`)
	}
	if strings.ContainsAny(word, "*?{$") {
		return "", false, false
	}
	word = lineAnchor.ReplaceAllString(word, "")
	switch {
	case strings.HasPrefix(word, "../"):
		return filepath.Join(projectRoot, word), false, true
	case strings.HasPrefix(word, "/"):
		return filepath.Clean(word), true, true
	}
	return "", false, false
}

// absentAtRoot reports that the first element of an absolute path is missing at
// the filesystem root. Such a word is a root-anchored pattern such as /.tools/,
// or a repository-relative path, not a host path (S1904).
func absentAtRoot(path string) bool {
	first, _, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	_, err := os.Stat(filepath.Join("/", first))
	return err != nil
}

// absentSibling reports that a ../ word names a first element outside the
// project that does not exist, as in an example such as ../x. The path is
// taken relative to the project root; its leading .. elements and the next
// element name the entry checked. A word with no leading .., or with no
// element after them, is not an absent sibling (adj 1498).
func absentSibling(path, projectRoot string) bool {
	rel, err := filepath.Rel(projectRoot, path)
	if err != nil {
		return false
	}
	elems := strings.Split(rel, string(filepath.Separator))
	k := 0
	for k < len(elems) && elems[k] == ".." {
		k++
	}
	if k == 0 || k == len(elems) {
		return false
	}
	_, err = os.Stat(filepath.Join(append([]string{projectRoot}, elems[:k+1]...)...))
	return err != nil
}

// newFileWords returns the paths that a Files section names in backticks
// where a (new) mark follows the span itself, with nothing but spaces or
// tabs between them (S1512). A (new) after a symbol or a note does not count.
// The slice creates those files, so they may not exist yet (S1904).
func newFileWords(files, projectRoot string) map[string]bool {
	paths := map[string]bool{}
	for _, line := range strings.Split(files, "\n") {
		for _, loc := range backticked.FindAllStringSubmatchIndex(line, -1) {
			if !codemap.MarkedNew(line[loc[3]+1:]) {
				continue
			}
			for _, word := range strings.Fields(line[loc[2]:loc[3]]) {
				if path, _, ok := citedWord(word, projectRoot); ok {
					paths[path] = true
				}
			}
		}
	}
	return paths
}

// refusedPath reports whether a cited path is never granted: the home dir, an
// ancestor of it, any dot entry under it, or anything in ork's run store or
// holding it (XDG_STATE_HOME may place the store outside the home dir). This
// keeps the home-read denial of adj 998 for credential and login files. It also
// refuses (adj 1030, roles.cited-grant-bounds) the project root and its
// ancestors. A file's parent becomes the --add-dir, so a file is refused when
// its parent is the home dir, the project root or an ancestor of either, or
// holds the run store. System dirs are refused too (see systemPath; adj 1036).
func refusedPath(path string, file bool, home, projectRoot, storeRoot, tempDir string) bool {
	wide := func(dir string) bool {
		return pathUnder(dir, home) || pathUnder(dir, projectRoot) || pathUnder(dir, storeRoot)
	}
	if systemPath(path, tempDir) || wide(path) || file && wide(filepath.Dir(path)) || pathUnder(storeRoot, path) {
		return true
	}
	rel, err := filepath.Rel(home, path)
	return err == nil && pathUnder(home, path) && strings.HasPrefix(rel, ".")
}

// grantRoots are the dirs a grant is judged against: the home dir, the project
// root, the run store root and the temp dir.
type grantRoots struct{ home, project, store, temp string }

// resolved returns the roots with their symlinks resolved, or each as it is when
// that fails. A symlink's target is judged against them (adj 1030).
func (r grantRoots) resolved() grantRoots {
	return grantRoots{home: resolvePath(r.home), project: resolvePath(r.project), store: resolvePath(r.store), temp: resolvePath(r.temp)}
}

// resolvePath is path with its symlinks resolved, or path itself when that fails.
func resolvePath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return path
}

// refuses is the two-step test of a cited path and of an owner read path (adj
// 1030, adj 1036): the path as written must not be refused against r, and neither
// may its resolved symlink target against resolved, the resolved roots.
func (r grantRoots) refuses(path string, file bool, resolved grantRoots) bool {
	if refusedPath(path, file, r.home, r.project, r.store, r.temp) {
		return true
	}
	target, err := filepath.EvalSymlinks(path)
	return err == nil && refusedPath(target, file, resolved.home, resolved.project, resolved.store, resolved.temp)
}

// readGrantPaths checks the paths an owner answer grants read access to (adj 1274,
// roles.answer-read-grant). A path must be absolute, or start with ../ and resolve
// against the project root as a cited path does. It must exist, hold no newline,
// and pass refuses. A path in the worktree or under the project's .scratch is
// already readable, so it is dropped without an error. Any other failure is a
// refusal that names the path as the owner wrote it.
func readGrantPaths(paths []string, projectRoot, worktree, home, storeRoot string) ([]string, error) {
	roots := grantRoots{home: home, project: projectRoot, store: storeRoot, temp: os.TempDir()}
	resolved := roots.resolved()
	var granted []string
	for _, word := range paths {
		if strings.Contains(word, "\n") {
			return nil, refusef("read path %q holds a newline", word)
		}
		if !filepath.IsAbs(word) && !strings.HasPrefix(word, "../") {
			return nil, refusef("read path %s is neither absolute nor a ../ path of the project", word)
		}
		path := filepath.Clean(word)
		if !filepath.IsAbs(path) {
			path = filepath.Join(projectRoot, word)
		}
		info, err := os.Stat(path)
		if err != nil {
			if path != word {
				return nil, refusef("read path %s does not exist (looked at %s)", word, path)
			}
			return nil, refusef("read path %s does not exist", word)
		}
		if pathUnder(worktree, path) || pathUnder(filepath.Join(projectRoot, ".scratch"), path) {
			continue
		}
		if roots.refuses(path, !info.IsDir(), resolved) {
			return nil, refusef("read path %s is refused: an owner read grant cannot cover it (adj 1030, adj 1036)", word)
		}
		// A granted path the daemon cannot read would stop the round that copies
		// or reads it, so it is refused here, at the answer.
		f, err := os.Open(path)
		if err != nil {
			return nil, refusef("read path %s cannot be read: %v", word, err)
		}
		_ = f.Close()
		granted = append(granted, path)
	}
	return granted, nil
}

// CheckReadPaths checks the read paths of an owner answer with the run's project
// path, worktree and store root (readGrantPaths). It records nothing.
func (e *Engine) CheckReadPaths(paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return readGrantPaths(paths, e.proj.Path, e.run.Snapshot().Worktree, home, filepath.Dir(filepath.Dir(e.run.Dir())))
}

// ownerReadPaths returns the read paths of every question of rec that still pass
// the check, sorted, each path once (adj 1274). A path that fails now, such as one
// deleted or retargeted since the answer, is left out without an error, so it does
// not stop the run.
func (e *Engine) ownerReadPaths(rec runrec.Record) []string {
	var paths []string
	for _, q := range rec.Questions {
		paths = append(paths, q.ReadPaths...)
	}
	slices.Sort(paths)
	var out []string
	for _, p := range slices.Compact(paths) {
		if ok, err := e.CheckReadPaths([]string{p}); err == nil {
			out = append(out, ok...)
		}
	}
	return slices.Compact(out)
}

// checkRowPaths returns the paths outside the worktree that a Check row may take
// (S1206, adj 1309): the cited paths that exist, and the owner's read grants (adj
// 1274). It reads the slice from the project root, so a role's slicer edit on its
// branch cannot widen the set (adj 1029). A missing path is left out, so its row
// stays not run and the run does not pause.
func (e *Engine) checkRowPaths(ctx context.Context, rec runrec.Record) ([]string, error) {
	raw, err := e.d.Slicer.ShowRaw(ctx, e.proj.Path, rec.Item)
	if err != nil {
		return nil, err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	granted, _ := citedPaths(raw, e.proj.Path, rec.Worktree, home, filepath.Dir(filepath.Dir(e.run.Dir())))
	return withReadGrants(granted, e.ownerReadPaths(rec)), nil
}

// citedOnly returns the paths of cited that the owner did not grant (adj 1274), so
// the brief names the slice's own cited paths apart from the grants.
func citedOnly(cited, owner []string) []string {
	var out []string
	for _, p := range cited {
		if !slices.Contains(owner, p) {
			out = append(out, p)
		}
	}
	return out
}

// withReadGrants adds the owner's read paths to the granted paths, sorted, each
// path once (adj 1274).
func withReadGrants(granted, owner []string) []string {
	all := append(slices.Clone(granted), owner...)
	slices.Sort(all)
	return slices.Compact(all)
}

// pathUnder reports whether path is dir or inside it, by their names alone.
func pathUnder(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// admittedCheckLines returns the exact allowlist entry of each env-prefixed
// Check line a Claude role may run in-round (adj 1029): every env value is an
// absolute path in a granted one, no name changes how a program is found, loaded
// or built, and the command after the env words is one checkStage accepts and
// the role may already run. So the prefix only adds a read-only path.
func admittedCheckLines(rows []sliceCheck, granted []string, worktree string, allow []string) []string {
	var out []string
	for _, row := range rows {
		// A comma or parenthesis would split the --allowedTools list, and a
		// `*` would make the entry a pattern.
		if strings.ContainsAny(row.command, ",()*") || !plainCheckSyntax(row.command) {
			continue
		}
		rest, ok := afterCitedEnv(row.command, granted)
		if !ok || checkStage(rest, worktree, worktree).notRun != "" || !checkCommandRunnable(rest, worktree, allow) {
			continue
		}
		if entry := "Bash(" + row.command + ")"; !slices.Contains(out, entry) {
			out = append(out, entry)
		}
	}
	return out
}

// afterCitedEnv returns the command after its leading NAME=VALUE words. It is
// false when there is no such word or one of them is not admitted.
func afterCitedEnv(command string, granted []string) (string, bool) {
	i, words := 0, 0
	for {
		for i < len(command) && (command[i] == ' ' || command[i] == '\t') {
			i++
		}
		word, end := scanWord(command, i)
		// The raw text must match: a shell takes a quoted name as a program.
		if !envAssignment.MatchString(command[i:end]) {
			return command[i:], words > 0
		}
		name, value, _ := strings.Cut(word.text, "=")
		// pathUnder cleans the value, and holds no relative one under a granted
		// path, which is absolute.
		if refusedEnvName(name) || !slices.ContainsFunc(granted, func(dir string) bool { return pathUnder(dir, value) }) {
			return "", false
		}
		i, words = end, words+1
	}
}

// refusedEnvName reports an environment name that changes which program runs or
// what it loads (adj 1029).
func refusedEnvName(name string) bool {
	switch name {
	case "PATH", "HOME", "BASH_ENV", "ENV", "IFS", "GOFLAGS", "GOTOOLCHAIN", "GOROOT", "GOPATH", "GOCACHE":
		return true
	}
	return strings.HasPrefix(name, "LD_") || strings.HasPrefix(name, "DYLD_") || strings.HasPrefix(name, "GIT_")
}
