// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// baseOverlayLimit caps the files a role's Base overlays section lists.
const baseOverlayLimit = 20

const baseOverlayVetTimeout = 2 * time.Minute
const baseOverlayTestTimeout = 2 * time.Minute

// baseOverlaySlowRun is the package run time from which an entry says the run
// was slow and points to -run NAME (S1684).
const baseOverlaySlowRun = 60 * time.Second
const baseOverlaySlowRunFormat = " The full package run took %ds; add -run NAME before the package to run one test."

const baseOverlayPassNote = "Passes in full with this file reverted: no test in the package fails for this change, so no test in this package covers it."

// baseOverlayMaxCount caps the -count of the automatic pass run, which takes
// the -count the slice's Check runs the package with (S1693).
const baseOverlayMaxCount = 20
const baseOverlayPassCountFormat = "Passes in full with this file reverted (run %d times, as the Check runs it):"

// baseOverlayGuardMarker is the doc-comment line (`// ork:passes-on-base`) with
// which a test says it passes on the base by design, as a guard against
// over-skipping or as a test that asserts that something does not happen
// or as a guard against a bug only the slice's own new code could add
// (S682, adj 732; S775, adj 801; S1039, adj 911). The Test line then ends with
// baseOverlayGuardNote, and the intro adds baseOverlayGuardIntro when such a
// line is listed.
const baseOverlayGuardMarker = "ork:passes-on-base"
const baseOverlayGuardNote = "Passes on the base by design: it guards against over-skipping, asserts that something does not happen, or guards against a bug only this slice's own new code could add, so green with the file reverted is expected."
const baseOverlayGuardIntro = "A `Test` line that ends with the guard note is meant to stay green with the file reverted."

// baseOverlayFirstLinesNote tells the reviewer a failed overlay run is named by
// its first lines, so output cut off after them still counts as red (S854).
const baseOverlayFirstLinesNote = "A failed run is named by its first lines: the --- FAIL: line with the test name and the file:line of the first message. Output cut off after them still shows the run is red; do not run it again to see the rest."

// baseOverlayCollateralNote explains expected collateral reds from shared bytes
// and tells the reviewer to match failed test names (S957, S1069).
const baseOverlayCollateralNote = "A change to a value many tests compare byte for byte, such as a shared constant, a template field or a golden text, makes each of those tests fail with the file reverted, tests older than this slice included, and a test that checks exact bytes fails at every assertion. Match each --- FAIL: test name to the slice's Failing tests; do not count the failures."

// baseOverlaySeqNote explains shifted fake reply sequences and directs the
// reviewer to read the first failure message (S1078).
const baseOverlaySeqNote = "A test whose fake commands answer with a fixed sequence of replies (a clitest route with Seq) gets every later reply shifted when the reverted file makes one call more or fewer, so it can fail at an earlier step with a message that is not about the behavior it names. Read the first failure message: a red at an earlier step does not show that the test covers this file."

// baseOverlayHookNote warns that a test can fail on the base only because a hook
// or callback it relies on is nil or never called there (S1005).
const baseOverlayHookNote = "A test can also fail with the file reverted only because a hook or callback it relies on, such as a request's OnEvent, is nil or never called on the base, so its assertion fails before the behavior it names is reached. Read the first failure message: a red that comes from a missing hook does not show that the test covers this file's behavior."

// baseOverlayFastPassNote asks for a -v rerun of a suspiciously fast pass.
// S1271, adj 968: an advisory note on very fast passes.
const baseOverlayFastPassNote = "A test that starts a fake subprocess yet passes in well under a millisecond may not have run it; rerun it with -v and read that it ran before counting the pass."

// baseOverlayInnerBuildLine ends the entry of a changed non-test Go file whose
// package's tests run go build themselves (S1636, see testsBuildThemselves).
const baseOverlayInnerBuildLine = "\n  - Inconclusive here: this package's tests run go build themselves, and that inner build ignores -overlay, so a pass under this overlay does not show the test misses the change."

// baseOverlayFakecliLine ends the entry of a changed internal/clitest/clitest.go
// (S1722): the fakecli binary is built at runtime without -overlay.
const baseOverlayFakecliLine = "\n  - Inconclusive for fake calls: the fakecli binary that clitest's fakes run is built at runtime without -overlay, so no overlay of this file, importer lines included, changes what a fake call does. A pass does not show that a test misses a change to that code."

// baseOverlayImporterPointer follows the pass note when importer lines are listed
// for the file (S659, adj 723); baseOverlayImporterFailFormat names each listed
// importer whose vet failed.
const baseOverlayImporterPointer = "A test in a package that imports this one may still cover it: see the importer lines below."
const baseOverlayImporterFailFormat = "%s does not build with this file reverted, so code or a test there uses it."

// The os.ReadFile sentences of S715: an overlay replaces a file for the compiler
// only, so a test that reads the reverted file with os.ReadFile still sees the
// worktree file. The Test line gets baseOverlayDiskReadLineNote, the entry gets
// baseOverlayDiskReadEntryNote in place of the pass note and its importer
// sentences, and the intro adds baseOverlayDiskReadIntro (adj 618 keeps the run).
const baseOverlayDiskReadLineNote = "Unaffected by overlays: it reads this file from disk with os.ReadFile, so the overlay does not change what it sees."
const baseOverlayDiskReadEntryNote = "A test reads this file from disk with os.ReadFile and is unaffected by the overlay, so this entry does not say the package passes in full."
const baseOverlayDiskReadIntro = "When a test reads the reverted file from disk with `os.ReadFile`, it is unaffected by the overlay, and the entry does not say the package passes in full."

const baseOverlayTestOnlyNote = "Every changed Go file is a test file, so a base overlay cannot isolate the product change: the tests are part of the change. Read each file's base version with `git show` instead."

// baseOverlayFocusedIntro introduces added test commands in test-only changes (S869).
const baseOverlayFocusedIntro = "Each Focused test line runs one test function this slice added to a changed test file, on the worktree as it is, so a test the implementer's mutation table names can be rerun in one plain command. A command changes nothing in the tree."

// S900, adj 883: added tests have priority and a separate cap.
const baseOverlayAddedFirstNote = "Test lines for tests this slice added come first and have their own cap of 20."

// S900, adj 873, 875, 886: keep the branch API while disabling its new calls.
// S1046, S1025: name the file scope and the branch bodies of added functions.
const baseOverlayAPIKeptIntro = "A \"Base bodies, this slice's API kept\" line reverts every function body of the file to the base but keeps the declarations this slice added and the signatures it changed, so tests that call a new helper or a changed signature still build, and a test of the new behavior or of a new call should fail. Add -run NAME before the package to run one test. It reverts this file only: every other changed file stays as on the branch, so a test whose new behavior lives in another changed file still passes under it; use that file's own entry. A function this slice added keeps its branch body, so a test that calls only an entirely new function still passes under it; such a test turns red only under the plain revert command. A test that replaces a seam, such as a function variable or field the slice's new call reads, fails under it only because the base bodies never call the seam; check that the fake ran, for example a call count above zero, before counting that red as coverage of the behavior (S1433)."
const baseOverlayAPIKeptLineFormat = "\n  - Base bodies, this slice's API kept (%s from the branch; every function body of this file from the base, so the slice's new behavior and new calls in this file are off): `%s`"
const baseOverlayAPIKeptNewFuncsFormat = ". New functions keep their branch body here (%s), so a test that calls only them still passes; run the plain revert command above for such a test."
const baseOverlayAPIKeptFailFormat = "\n  - Base bodies, this slice's API kept (%s from the branch): does not build: %s."

// S1224, adj 950: an advisory hint when the API-kept overlay does not build.
const baseOverlayAPIKeptFailHint = " To check the new behavior without it, copy the file into your temp directory, revert only the bodies the slice changed there while keeping its new signatures, and overlay that copy with go test -overlay; otherwise rest on the implementer's mutation table."

// S1064, adj 1026: a base call builds against a signature that gained
// parameters when it passes their zero values.
const baseOverlayWiringIntro = "A \"Wiring-only revert\" line reverts this file's function bodies to the base, keeps the declarations this slice added to this file, and passes the zero value for each parameter this slice added to a function of the same package, so a test of what the call now passes should fail. It reverts this file only. Add -run NAME before the package to run one test."
const baseOverlayWiringLineFormat = "\n  - Wiring-only revert (zero values passed for the parameters this slice added to %s): `%s`"
const baseOverlayWiringFailFormat = "\n  - Wiring-only revert (zero values passed to %s): does not build: %s."

// innerGoBuildPattern matches a test file that runs go build, go run or go
// install as a subprocess, such as exec.Command("go", "build", ...) (S1636).
var innerGoBuildPattern = regexp.MustCompile(`"go", ?"(build|run|install)"`)

// testsBuildThemselves reports whether a _test.go file directly in dir runs go
// build, go run or go install (S1636). The inner build ignores -overlay, so a
// base overlay pass there does not show the test misses the change. An
// unreadable directory reports false.
func testsBuildThemselves(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		source, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err == nil && innerGoBuildPattern.Match(source) {
			return true
		}
	}
	return false
}

// baseOverlayOlderBinaryNote opens the section when the running ork binary is
// behind main (S598, *proposed*; adj 591): that binary may have no vet step, or
// an older one, so the list may offer commands that do not build.
const baseOverlayOlderBinaryNote = "Note: an ork binary older than this slice's code made this list, so it may offer commands that do not build."

// baseOverlaySliceChangeNote follows the older-binary note when the slice's own
// changed paths include this file (S702, adj 741). The binary that runs the
// round is built from main, so it lacks the slice's change here, whether or not
// it is behind main, and lines the slice adds are not in the list.
const baseOverlaySliceChangeNote = "Note: this slice changes `internal/engine/baseoverlay.go`, which builds this section, and the ork binary that ran this round predates that change. Lines the slice adds to this section, such as a new kind of line, are not in this list. Read the slice's diff of that file for them."

// baseOverlaySection lists base reads for changed files and checks overlays for
// non-test Go files (S554, S593, S596), offering test commands unless vet exits
// non-zero. Per-file commands run tests with only that file reverted to the
// merge base; when none builds,
// it tries reverting all written files together. The reviewer can confirm
// that a test the slice added fails without the product change, with no write
// to the tree. ork writes the base copy and the overlay JSON into tmpDir, the
// role's process temp directory. Like the decision paths check, a failure
// is advisory: the section says the check is incomplete and never pauses the
// run. Other files get git show commands. A .NET diff (no Go file, and a .cs or
// .csproj file) says instead that a .NET slice has no overlay or revert command
// (adj 1223). It returns nil when no file changed.
func (e *Engine) baseOverlaySection(ctx context.Context, rec runrec.Record, tmpDir string, change branchChangeResult, checkBody string, named []string) *BriefSection {
	const title = "Base overlays"
	mergeBase, changed, err := change.MergeBase, change.Paths, change.Err
	if err == nil && mergeBase == "" {
		err = errors.New("the merge base is empty")
	}
	if err != nil {
		return &BriefSection{Title: title, Body: "Check incomplete: the branch diff against the base could not be read. Trace the base version of each changed file yourself with `git show` (`git -C " + ShellWord(rec.Worktree) + " show MERGEBASE:PATH`); this does not block the run."}
	}
	changesOverlayCode := slices.Contains(changed, "internal/engine/baseoverlay.go")
	var goFiles, testFiles, otherFiles []string
	hasGoTest := false
	for _, p := range changed {
		if baseOverlayTrackingPath(p) {
			continue
		}
		hasGoTest = hasGoTest || strings.HasSuffix(p, "_test.go")
		if strings.HasSuffix(p, "_test.go") {
			testFiles = append(testFiles, p)
		}
		if strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") {
			goFiles = append(goFiles, p)
		} else {
			otherFiles = append(otherFiles, p)
		}
	}
	testOnly := len(goFiles) == 0 && hasGoTest
	slices.Sort(goFiles)
	goFiles = slices.Compact(goFiles)
	slices.Sort(testFiles)
	testFiles = slices.Compact(testFiles)
	slices.Sort(otherFiles)
	otherFiles = slices.Compact(otherFiles)
	if len(goFiles) == 0 && len(otherFiles) == 0 {
		return nil
	}
	// adj 1223: a diff with no Go file and a .cs or .csproj file gets the .NET
	// sentence in place of the Go-only one. It is computed before otherFiles is cut.
	dotNet := len(goFiles) == 0 && len(testFiles) == 0 && slices.ContainsFunc(otherFiles, func(p string) bool {
		return strings.HasSuffix(p, ".cs") || strings.HasSuffix(p, ".csproj")
	})
	// Read each Go file's base copy once, then list the files new in the slice
	// first (each group in name order), so a new file's own revert and added tests
	// lead the section and survive the cap (S1258).
	type goRead struct {
		path, key, replacement string
		isNew                  bool
		err                    error
	}
	reads := make([]goRead, 0, len(goFiles))
	for _, p := range goFiles {
		read := goRead{path: p}
		read.isNew, read.key, read.replacement, read.err = e.writeRevCopy(ctx, rec, filepath.Join(tmpDir, "base"), mergeBase, p)
		reads = append(reads, read)
	}
	slices.SortStableFunc(reads, func(a, b goRead) int {
		switch {
		case a.isNew == b.isNew:
			return 0
		case a.isNew:
			return -1
		}
		return 1
	})
	leftOut := 0
	if len(reads) > baseOverlayLimit {
		leftOut = len(reads) - baseOverlayLimit
		reads = reads[:baseOverlayLimit]
	}
	goFiles = goFiles[:0]
	for _, read := range reads {
		goFiles = append(goFiles, read.path)
	}
	closure := append(slices.Clone(goFiles), testFiles...)
	otherLeftOut := 0
	if len(otherFiles) > baseOverlayLimit {
		otherLeftOut = len(otherFiles) - baseOverlayLimit
		otherFiles = otherFiles[:baseOverlayLimit]
	}

	var entries, unread []string
	testLines, testLeftOut := 0, 0
	addedTestLines := 0
	guardListed := false
	helperLines, helperLeftOut := 0, 0
	// baseRead reads a changed file's base version once, for the helper lines and
	// the other-file lines alike.
	type baseVersion struct {
		source string
		err    error
	}
	baseReads := make(map[string]baseVersion)
	baseRead := func(f string) (string, error) {
		read, ok := baseReads[f]
		if !ok {
			read.source, read.err = e.gitRead(ctx, rec.Worktree, "show", mergeBase+":"+f)
			baseReads[f] = read
		}
		return read.source, read.err
	}
	// helpersOf lists the helpers the slice added to a changed test file; a base
	// read error other than a path the base lacks leaves the file without helpers
	// (the other-file lines report it), as an unparseable file does.
	helperCache := make(map[string][]testHelper)
	helpersOf := func(f string) []testHelper {
		if helpers, ok := helperCache[f]; ok {
			return helpers
		}
		var helpers []testHelper
		if filepath.IsLocal(f) {
			base, err := baseRead(f)
			if err == nil || notInBase(err) {
				helpers = testHelpers(rec.Worktree, f, []byte(base), err == nil)
			}
		}
		helperCache[f] = helpers
		return helpers
	}
	addedCache := make(map[string]map[string]bool)
	addedOf := func(f string) map[string]bool {
		if added, ok := addedCache[f]; ok {
			return added
		}
		var added map[string]bool
		if filepath.IsLocal(f) {
			source, err := baseRead(f)
			if err == nil || notInBase(err) {
				added = make(map[string]bool)
				for _, name := range addedTestNames(rec.Worktree, f, source, err == nil) {
					added[name] = true
				}
			}
		}
		addedCache[f] = added
		return added
	}
	changedCache := make(map[string]map[string]bool)
	changedOf := func(f string) map[string]bool {
		if found, ok := changedCache[f]; ok {
			return found
		}
		var found map[string]bool
		if filepath.IsLocal(f) {
			if source, err := baseRead(f); err == nil {
				found = make(map[string]bool)
				for _, name := range changedTestNames(rec.Worktree, f, source) {
					found[name] = true
				}
			}
		}
		changedCache[f] = found
		return found
	}
	var sample string
	vetNoted := false
	noteVet := func(output string) {
		if vetNoted {
			return
		}
		vetNoted = true
		if strings.HasPrefix(output, "go vet exit ") {
			return
		}
		for _, line := range strings.Split(output, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			runes := []rune(line)
			if len(runes) > 200 {
				line = string(runes[:200])
			}
			sample = strings.NewReplacer("|", "/", "`", "'").Replace(line)
			return
		}
	}
	replacements := make(map[string]string)
	var packages []string
	commands := 0
	hasRevertedTests := false
	// head and tail are the entry text before and after the pass note position;
	// the note is put in once the importer lines are known (S659).
	type builtOverlay struct {
		file, overlay, head, tail string
		index, count              int
		passed, diskRead, inner   bool
		took                      time.Duration
	}
	var built []builtOverlay
	clitestIndex := -1
	type apiCandidate struct {
		file     string
		n, index int
		built    bool
	}
	var apiCandidates []apiCandidate
	// The base and branch sources of the listed files, by package directory
	// (S1064). A file that cannot be read, such as a deleted one, is left out.
	baseSources := make(map[string]map[string][]byte)
	branchSources := make(map[string]map[string][]byte)
	addSource := func(sources map[string]map[string][]byte, file, from string) {
		content, err := os.ReadFile(from)
		if err != nil {
			return
		}
		dir := path.Dir(file)
		if sources[dir] == nil {
			sources[dir] = make(map[string][]byte)
		}
		sources[dir][file] = content
	}
	// innerBuild caches testsBuildThemselves by package directory (S1636).
	innerBuild := make(map[string]bool)
	innerBuildOf := func(dir string) bool {
		v, ok := innerBuild[dir]
		if !ok {
			v = testsBuildThemselves(filepath.Join(rec.Worktree, dir))
			innerBuild[dir] = v
		}
		return v
	}
	for _, read := range reads {
		p, isNew, key, replacement := read.path, read.isNew, read.key, read.replacement
		n := len(entries) + 1
		overlayFile := filepath.Join(tmpDir, fmt.Sprintf("overlay-%d.json", n))
		if read.err != nil || writeOverlayJSON(overlayFile, map[string]string{key: replacement}) != nil {
			unread = append(unread, "`"+p+"`")
			continue
		}
		replacements[key] = replacement
		packages = append(packages, packageArg(p))
		line := "- `" + p + "`"
		if isNew {
			line += " (new in this slice; the overlay hides it)"
		}
		// When vet names other changed Go or test files, revert them in the same overlay
		// and vet again, one round per listed file at most (S634, adj 630).
		replace := map[string]string{key: replacement}
		var added []string
		output, failed := e.overlayVetOutput(ctx, rec, overlayFile, packageArg(p))
		if failed {
			noteVet(output)
		}
		for round := 0; failed && round < len(closure); round++ {
			var next []string
			for _, f := range namedChangedFiles(output, rec.Worktree, closure, path.Dir(p)) {
				if f != p && !slices.Contains(added, f) {
					next = append(next, f)
				}
			}
			if len(next) == 0 {
				break
			}
			grown := maps.Clone(replace)
			copied := true
			for _, f := range next {
				_, k, r, err := e.writeRevCopy(ctx, rec, filepath.Join(tmpDir, "base"), mergeBase, f)
				if err != nil {
					copied = false
					break
				}
				grown[k] = r
			}
			if !copied || writeOverlayJSON(overlayFile, grown) != nil {
				break
			}
			replace = grown
			added = append(added, next...)
			output, failed = e.overlayVetOutput(ctx, rec, overlayFile, packageArg(p))
			if failed {
				noteVet(output)
			}
		}
		if len(added) > 0 {
			line += " (with `" + strings.Join(added, "`, `") + "` reverted too)"
		}
		var revertedTests []string
		for _, f := range added {
			if strings.HasSuffix(f, "_test.go") {
				revertedTests = append(revertedTests, f)
			}
		}
		hasRevertedTests = hasRevertedTests || len(revertedTests) > 0
		addSource(branchSources, p, key)
		if !isNew {
			addSource(baseSources, p, replacement)
			apiCandidates = append(apiCandidates, apiCandidate{file: p, n: n, index: len(entries), built: !failed})
		}
		if failed {
			if p == "internal/clitest/clitest.go" {
				clitestIndex = len(entries)
			}
			entries = append(entries, line+": does not build: "+vetMessage(output)+". Trace its base version with `git -C "+ShellWord(rec.Worktree)+" show "+ShellWord(mergeBase+":"+p)+"` instead.")
			continue
		}
		command := fmt.Sprintf("go -C %s test -overlay %s -count=1 %s", ShellWord(rec.Worktree), ShellWord(overlayFile), ShellWord(packageArg(p)))
		head := line + ": `" + command + "`"
		passed := false
		var took time.Duration
		count := checkTestCount(checkBody, packageArg(p))
		if len(revertedTests) > 0 {
			head += ". Tests this slice added in `" + strings.Join(revertedTests, "`, `") + "` do not run."
		} else {
			passed, took = e.overlayPackagePasses(ctx, rec, overlayFile, packageArg(p), count)
		}
		var entry string
		diskRead := false
		type rankedTest struct {
			overlayTest
			added bool
			// focus is set for a test the slice names or whose body changed (adj 1294).
			focus bool
		}
		var tests []rankedTest
		for _, f := range testFiles {
			if path.Dir(f) != path.Dir(p) || slices.Contains(revertedTests, f) {
				continue
			}
			for _, test := range testNames(rec.Worktree, f, path.Base(p)) {
				tests = append(tests, rankedTest{test, addedOf(f)[test.name], slices.Contains(named, test.name) || changedOf(f)[test.name]})
			}
		}
		slices.SortStableFunc(tests, func(a, b rankedTest) int {
			if a.added == b.added {
				return 0
			}
			if a.added {
				return -1
			}
			return 1
		})
		// adj 1294: when a candidate is named or changed, the entry lists only the
		// added, named and changed tests and counts the others.
		narrowed := slices.ContainsFunc(tests, func(test rankedTest) bool { return test.focus })
		narrowedOut := 0
		for _, test := range tests {
			// A test the cap leaves out still decides the entry's sentence.
			diskRead = diskRead || test.readsFile
			if narrowed && !test.added && !test.focus {
				narrowedOut++
				continue
			}
			counter := &testLines
			if test.added {
				counter = &addedTestLines
			}
			if *counter >= baseOverlayLimit {
				testLeftOut++
				continue
			}
			entry += fmt.Sprintf("\n  - Test `%s`: `go -C %s test -overlay %s -count=1 -run %s %s`", test.name, ShellWord(rec.Worktree), ShellWord(overlayFile), ShellWord(perTestRunPattern(test.name)), ShellWord(packageArg(p)))
			// Both notes end in a period, so the guard note follows the disk-read
			// note after a space.
			guardSep := ". "
			if test.readsFile {
				entry += ". " + baseOverlayDiskReadLineNote
				guardSep = " "
			}
			if test.guard {
				entry += guardSep + baseOverlayGuardNote
				guardListed = true
			}
			*counter++
		}
		if narrowedOut > 0 {
			entry += "\n" + baseOverlayNarrowedNote(narrowedOut)
		}
		// Helpers the slice added to the changed test files of this package, which
		// a probe in the package may call (S675, adj 727: per entry).
		for _, f := range testFiles {
			if path.Dir(f) != path.Dir(p) || slices.Contains(revertedTests, f) {
				continue
			}
			for _, helper := range helpersOf(f) {
				if helperLines >= baseOverlayLimit {
					helperLeftOut++
					continue
				}
				entry += fmt.Sprintf("\n  - Helper `%s` (`%s:%d`): `%s`", helper.Name, f, helper.Line, helper.Signature)
				helperLines++
			}
		}
		if len(revertedTests) > 0 {
			productOverlay := filepath.Join(tmpDir, fmt.Sprintf("overlay-%d-product.json", n))
			if writeOverlayJSON(productOverlay, map[string]string{key: replacement}) == nil {
				entry += fmt.Sprintf("\n  - Product file only, with this slice's tests kept (a test that needs a new symbol fails to build, which shows it is red): `go -C %s test -overlay %s -count=1 %s`", ShellWord(rec.Worktree), ShellWord(productOverlay), ShellWord(packageArg(p)))
			}
		}
		if p == "internal/clitest/clitest.go" {
			clitestIndex = len(entries)
		}
		built = append(built, builtOverlay{file: p, overlay: overlayFile, head: head, tail: entry, index: len(entries), count: count, passed: passed, diskRead: diskRead, inner: innerBuildOf(path.Dir(p)), took: took})
		entries = append(entries, head+entry)
		commands++
	}
	var importerEntries []string
	importerLeftOut := 0
	importerIncomplete := false
	listedImporters := make(map[string]int)
	failedImporters := make(map[string][]string)
	if commands > 0 {
		importers, err := e.baseOverlayImporters(ctx, rec)
		importerIncomplete = err != nil
		if err == nil {
			for _, entry := range built {
				for _, pkg := range importers[packageArg(entry.file)] {
					if len(importerEntries) >= baseOverlayLimit {
						importerLeftOut++
						continue
					}
					listedImporters[entry.file]++
					line := "- Importer `" + pkg + "` of `" + entry.file + "`: "
					if output, failed := e.overlayVetOutput(ctx, rec, entry.overlay, pkg); failed {
						noteVet(output)
						// S1068: explain failures naming a sibling changed file.
						dir := strings.TrimPrefix(pkg, "./")
						candidates := slices.DeleteFunc(slices.Clone(closure), func(p string) bool {
							return p == entry.file || path.Dir(p) != dir
						})
						if named := namedChangedFiles(output, rec.Worktree, candidates, dir); len(named) > 0 {
							line += "does not build only because `" + strings.Join(named, "`, `") + "`, also changed on this branch, uses this file's changed API."
						} else {
							line += "does not build: " + vetMessage(output) + "."
						}
						failedImporters[entry.file] = append(failedImporters[entry.file], "`"+pkg+"`")
					} else {
						line += fmt.Sprintf("`go -C %s test -overlay %s -count=1 %s`", ShellWord(rec.Worktree), ShellWord(entry.overlay), ShellWord(pkg))
					}
					importerEntries = append(importerEntries, line)
				}
			}
		}
	}
	// The pass note is scoped to the package; it points to the importer lines
	// and names the listed importers that do not build (S659, adj 723).
	for _, entry := range built {
		slow := entry.took >= baseOverlaySlowRun
		if !entry.passed && !slow {
			continue
		}
		note := ""
		if entry.passed {
			if entry.diskRead {
				note = ". " + baseOverlayDiskReadEntryNote
			} else if !entry.inner && entry.file != "internal/clitest/clitest.go" {
				note = ". " + baseOverlayPassNote
				if entry.count > 1 {
					_, rest, _ := strings.Cut(baseOverlayPassNote, ":")
					note = ". " + fmt.Sprintf(baseOverlayPassCountFormat, entry.count) + rest
				}
				if listedImporters[entry.file] > 0 {
					note += " " + baseOverlayImporterPointer
				}
				if failed := failedImporters[entry.file]; len(failed) > 0 {
					note += " " + fmt.Sprintf(baseOverlayImporterFailFormat, strings.Join(failed, ", "))
				}
			}
		}
		if slow {
			if note == "" {
				note = "."
			}
			note += fmt.Sprintf(baseOverlaySlowRunFormat, int(entry.took/time.Second))
		}
		entries[entry.index] = entry.head + note + entry.tail
	}
	if len(replacements) >= 2 && commands == 0 {
		overlayFile := filepath.Join(tmpDir, "overlay-all.json")
		doc, err := json.Marshal(map[string]map[string]string{"Replace": replacements})
		if err == nil {
			err = os.WriteFile(overlayFile, append(doc, '\n'), 0o600)
		}
		line := fmt.Sprintf("- All changed Go files at once (%d files)", len(replacements))
		if err != nil {
			entries = append(entries, line+": Check incomplete: the combined overlay could not be written. Trace the base versions with `git show` instead.")
		} else {
			slices.Sort(packages)
			packages = slices.Compact(packages)
			if output, failed := e.overlayVetOutput(ctx, rec, overlayFile, packages...); failed {
				noteVet(output)
				entries = append(entries, line+": does not build: "+vetMessage(output)+". Trace the base versions with `git show` instead.")
			} else {
				command := "go -C " + ShellWord(rec.Worktree) + " test -overlay " + ShellWord(overlayFile) + " -count=1"
				for _, pkg := range packages {
					command += " " + ShellWord(pkg)
				}
				entries = append(entries, line+": `"+command+"`. Because no single-file overlay builds, this one reverts every file listed above together. Add `-run NAME` before the package list, one test per command, and never join test names in one `-run` pattern. A command changes nothing in the tree.")
			}
		}
	}

	apiListed, wiringListed := false, false
	for _, candidate := range apiCandidates {
		dir := path.Dir(candidate.file)
		base, hasBase := baseSources[dir][candidate.file]
		branch, hasBranch := branchSources[dir][candidate.file]
		if !hasBase || !hasBranch {
			continue
		}
		source, names, newFuncs, err := apiKeptSource(candidate.file, base, branch)
		if err != nil {
			continue
		}
		key := overlayKey(rec.Worktree, candidate.file)
		pkg := packageArg(candidate.file)
		start := base
		if len(names) > 0 {
			start = source
			merged := filepath.Join(tmpDir, "api", filepath.FromSlash(candidate.file))
			overlayFile := filepath.Join(tmpDir, fmt.Sprintf("overlay-%d-api.json", candidate.n))
			if writeSourceOverlay(overlayFile, key, merged, source) == nil {
				quoted := "`" + strings.Join(names, "`, `") + "`"
				if output, failed := e.overlayVetOutput(ctx, rec, overlayFile, pkg); failed {
					entries[candidate.index] += fmt.Sprintf(baseOverlayAPIKeptFailFormat, quoted, vetMessage(output)) + baseOverlayAPIKeptFailHint
					if candidate.built {
						entries[candidate.index] += " Use this file's plain revert command above instead."
					}
				} else {
					command := fmt.Sprintf("go -C %s test -overlay %s -count=1 %s", ShellWord(rec.Worktree), ShellWord(overlayFile), ShellWord(pkg))
					entries[candidate.index] += fmt.Sprintf(baseOverlayAPIKeptLineFormat, quoted, command)
					if len(newFuncs) > 0 {
						entries[candidate.index] += fmt.Sprintf(baseOverlayAPIKeptNewFuncsFormat, "`"+strings.Join(newFuncs, "`, `")+"`")
					}
					apiListed = true
				}
			}
		}
		// S1064, adj 1026: pass zero values for the parameters the base calls lack.
		wired, called, err := wiringRevertSource(candidate.file, start, baseSources[dir], branchSources[dir])
		if err != nil || len(called) == 0 {
			continue
		}
		copied := filepath.Join(tmpDir, "wiring", filepath.FromSlash(candidate.file))
		overlayFile := filepath.Join(tmpDir, fmt.Sprintf("overlay-%d-wiring.json", candidate.n))
		if writeSourceOverlay(overlayFile, key, copied, wired) != nil {
			continue
		}
		quoted := "`" + strings.Join(called, "`, `") + "`"
		if output, failed := e.overlayVetOutput(ctx, rec, overlayFile, pkg); failed {
			entries[candidate.index] += fmt.Sprintf(baseOverlayWiringFailFormat, quoted, vetMessage(output))
		} else {
			command := fmt.Sprintf("go -C %s test -overlay %s -count=1 %s", ShellWord(rec.Worktree), ShellWord(overlayFile), ShellWord(pkg))
			entries[candidate.index] += fmt.Sprintf(baseOverlayWiringLineFormat, quoted, command)
			wiringListed = true
		}
	}

	// The Inconclusive line goes last in its entry, after the API-kept and wiring
	// lines appended above (S1636).
	for _, entry := range built {
		if entry.inner {
			entries[entry.index] += baseOverlayInnerBuildLine
		}
	}
	if clitestIndex >= 0 {
		entries[clitestIndex] += baseOverlayFakecliLine
	}
	var body strings.Builder
	if len(goFiles) > 0 && e.d.behind(ctx, e.proj) {
		body.WriteString(baseOverlayOlderBinaryNote + "\n\n")
	}
	if changesOverlayCode {
		body.WriteString(baseOverlaySliceChangeNote + "\n\n")
	}
	if commands > 0 {
		guardIntro := ""
		addedIntro := ""
		if addedTestLines > 0 {
			addedIntro = baseOverlayAddedFirstNote + " "
		}
		if guardListed {
			guardIntro = baseOverlayGuardIntro + " "
		}
		for _, entry := range built {
			if entry.diskRead {
				guardIntro += baseOverlayDiskReadIntro + " "
				break
			}
		}
		body.WriteString("Each command runs one package's tests with that file reverted to the base version (the merge base with the main checkout's branch). ork wrote the base copies and the overlay files under your temp directory. A test this slice added for that file should fail with the file reverted. " + guardIntro + "An entry marked \"(with ... reverted too)\" reverts more than one file: the listed file and each file named after \"with\", all together in one overlay. To run one test, add `-run NAME` before the package in a command. Run one test per command and never join test names in one `-run` pattern you write: an unquoted pipe makes the command compound and it is denied as multiple operations. " + baseOverlayFirstLinesNote + " " + baseOverlayCollateralNote + " " + baseOverlaySeqNote + " " + baseOverlayHookNote + " " + baseOverlayFastPassNote + " " + addedIntro + "A command changes nothing in the tree. A Helper line names a function this slice added to a changed test file of the package (name, path:line, signature); a probe test in the same package may call it. A test that lists the package directory itself, for example with `os.ReadDir(\".\")`, reads the real disk, not the overlay, so it does not see a file an overlay adds or reverts: a probe for such a test must swap the source the test parses, in memory, instead of overlaying a file.\n\n")
	}
	if apiListed {
		body.WriteString(baseOverlayAPIKeptIntro + "\n\n")
	}
	if wiringListed {
		body.WriteString(baseOverlayWiringIntro + "\n\n")
	}
	if len(entries) > 0 {
		body.WriteString(strings.Join(entries, "\n"))
		body.WriteString("\n")
	}
	if len(importerEntries) > 0 {
		body.WriteString(strings.Join(importerEntries, "\n") + "\n")
	}
	if importerLeftOut > 0 {
		noun := "lines were"
		if importerLeftOut == 1 {
			noun = "line was"
		}
		fmt.Fprintf(&body, "\n%d more importer %s left out (ork lists at most %d).\n", importerLeftOut, noun, baseOverlayLimit)
	}
	if leftOut > 0 {
		if body.Len() > 0 {
			body.WriteString("\n")
		}
		noun := "files were"
		if leftOut == 1 {
			noun = "file was"
		}
		fmt.Fprintf(&body, "%d more changed Go %s left out (ork lists at most %d). Trace the rest yourself with `git show`.\n", leftOut, noun, baseOverlayLimit)
	}
	if testLeftOut > 0 {
		fmt.Fprintf(&body, "\n%d more test lines were left out (ork lists at most %d).\n", testLeftOut, baseOverlayLimit)
	}
	if helperLeftOut > 0 {
		fmt.Fprintf(&body, "\n%d more helper lines were left out (ork lists at most %d).\n", helperLeftOut, baseOverlayLimit)
	}
	if sample != "" {
		fmt.Fprintf(&body, "\nSample of a real `go vet` failure from these overlays: `%s`\n", sample)
	}
	for _, p := range otherFiles {
		if !filepath.IsLocal(p) || path.IsAbs(p) {
			unread = append(unread, "`"+p+"`")
			continue
		}
		_, err := baseRead(p)
		switch {
		case err == nil:
			fmt.Fprintf(&body, "- Other file `%s`: `git -C %s show %s`\n", p, ShellWord(rec.Worktree), ShellWord(mergeBase+":"+p))
		case notInBase(err):
			fmt.Fprintf(&body, "- Other file `%s`: new in this slice, no base version\n", p)
		default:
			unread = append(unread, "`"+p+"`")
		}
	}
	if otherLeftOut > 0 {
		noun := "files were"
		if otherLeftOut == 1 {
			noun = "file was"
		}
		fmt.Fprintf(&body, "\n%d more changed other %s left out (ork lists at most %d of them). Trace the rest yourself with `git show`.\n", otherLeftOut, noun, baseOverlayLimit)
	}
	if len(unread) > 0 {
		if body.Len() > 0 {
			body.WriteString("\n")
		}
		body.WriteString("Check incomplete: the base version of " + strings.Join(unread, ", ") + " could not be read. Trace it yourself with `git show` (`git -C " + ShellWord(rec.Worktree) + " show " + ShellWord(mergeBase) + ":PATH`); this does not block the run.\n")
	}
	if importerIncomplete {
		body.WriteString("\nCheck incomplete: the packages that import the reverted files could not be listed, so only each file's own package is offered.\n")
	}
	var fixtureLines []string
	fixtureCount, fixtureLeftOut, fixtureTests, fixtureTestsLeftOut := 0, 0, 0, 0
	for _, f := range testFiles {
		if !filepath.IsLocal(f) || slices.ContainsFunc(goFiles, func(p string) bool { return path.Dir(p) == path.Dir(f) }) {
			continue
		}
		base, err := baseRead(f)
		if err != nil {
			continue
		}
		key := overlayKey(rec.Worktree, f)
		branch, err := os.ReadFile(key)
		if err != nil {
			continue
		}
		source, names, err := fixtureRevertSource(f, []byte(base), branch)
		if err != nil || len(names) == 0 {
			continue
		}
		if fixtureCount >= baseOverlayLimit {
			fixtureLeftOut++
			continue
		}
		merged := filepath.Join(tmpDir, "fixture", filepath.FromSlash(f))
		if os.MkdirAll(filepath.Dir(merged), 0o700) != nil || os.WriteFile(merged, source, 0o600) != nil {
			continue
		}
		overlayFile := filepath.Join(tmpDir, fmt.Sprintf("overlay-fixture-%d.json", fixtureCount+1))
		if writeOverlayJSON(overlayFile, map[string]string{key: merged}) != nil {
			continue
		}
		fixtureCount++
		if output, failed := e.overlayVetOutput(ctx, rec, overlayFile, packageArg(f)); failed {
			fixtureLines = append(fixtureLines, fmt.Sprintf("- Fixture revert `%s`: does not build: %s.", f, vetMessage(output)))
			continue
		}
		command := fmt.Sprintf("go -C %s test -overlay %s -count=1", ShellWord(rec.Worktree), ShellWord(overlayFile))
		fixtureLines = append(fixtureLines, fmt.Sprintf("- Fixture revert `%s`: `%s %s`. It reverts `%s` to the base and keeps every Test function and every declaration this slice added, so a test that needs a fixture the slice changed should fail.", f, command, ShellWord(packageArg(f)), strings.Join(names, "`, `")))
		// adj 1294: the tests the slice added come first, then the existing tests it
		// names or changes, in source order. The other existing tests are counted,
		// but only when a named or changed one exists.
		addedNames, changedNames := addedOf(f), changedOf(f)
		var order []overlayTest
		all := testNames(rec.Worktree, f, path.Base(f))
		for _, test := range all {
			if addedNames[test.name] {
				order = append(order, test)
			}
		}
		existingKept, existingOut := false, 0
		for _, test := range all {
			if addedNames[test.name] {
				continue
			}
			if slices.Contains(named, test.name) || changedNames[test.name] {
				existingKept = true
				order = append(order, test)
			} else {
				existingOut++
			}
		}
		for _, test := range order {
			if fixtureTests >= baseOverlayLimit {
				fixtureTestsLeftOut++
				continue
			}
			fixtureLines = append(fixtureLines, fmt.Sprintf("  - Test `%s`: `%s -run %s %s`", test.name, command, ShellWord(perTestRunPattern(test.name)), ShellWord(packageArg(f))))
			fixtureTests++
		}
		if existingKept && existingOut > 0 {
			fixtureLines = append(fixtureLines, baseOverlayNarrowedNote(existingOut))
		}
	}
	if len(fixtureLines) > 0 {
		body.WriteString("\n" + strings.Join(fixtureLines, "\n") + "\n")
	}
	for _, cap := range []struct {
		name  string
		count int
	}{{"fixture revert", fixtureLeftOut}, {"fixture test", fixtureTestsLeftOut}} {
		if cap.count > 0 {
			noun := "lines were"
			if cap.count == 1 {
				noun = "line was"
			}
			fmt.Fprintf(&body, "\n%d more %s %s left out (ork lists at most %d).\n", cap.count, cap.name, noun, baseOverlayLimit)
		}
	}
	if testOnly {
		revertCount, revertLeftOut, testCount, testsLeftOut := 0, 0, 0, 0
		for _, f := range testFiles {
			if !filepath.IsLocal(f) {
				continue
			}
			base, err := baseRead(f)
			if err != nil {
				continue
			}
			var names []string
			for _, other := range testFiles {
				if other == f || !filepath.IsLocal(other) || path.Dir(other) != path.Dir(f) {
					continue
				}
				source, err := baseRead(other)
				if err == nil || notInBase(err) {
					names = append(names, addedTestNames(rec.Worktree, other, source, err == nil)...)
				}
			}
			if len(names) == 0 {
				continue
			}
			if revertCount >= baseOverlayLimit {
				revertLeftOut++
				continue
			}
			copy := filepath.Join(tmpDir, "testfile", filepath.FromSlash(f))
			if os.MkdirAll(filepath.Dir(copy), 0o700) != nil || os.WriteFile(copy, []byte(base), 0o600) != nil {
				continue
			}
			overlayFile := filepath.Join(tmpDir, fmt.Sprintf("overlay-testfile-%d.json", revertCount+1))
			if writeOverlayJSON(overlayFile, map[string]string{overlayKey(rec.Worktree, f): copy}) != nil {
				continue
			}
			revertCount++
			if output, failed := e.overlayVetOutput(ctx, rec, overlayFile, packageArg(f)); failed {
				fmt.Fprintf(&body, "\n- Test file revert `%s`: does not build: %s.\n", f, vetMessage(output))
				continue
			}
			command := fmt.Sprintf("go -C %s test -overlay %s -count=1", ShellWord(rec.Worktree), ShellWord(overlayFile))
			fmt.Fprintf(&body, "\n- Test file revert `%s`: `%s %s`. It puts the base version of `%s` back while every other file stays as on the branch, so a test this slice added elsewhere in the package that guards `%s` should fail.\n", f, command, ShellWord(packageArg(f)), f, f)
			for _, name := range names {
				if testCount >= baseOverlayLimit {
					testsLeftOut++
					continue
				}
				fmt.Fprintf(&body, "  - Test `%s`: `%s -run %s %s`\n", name, command, ShellWord(perTestRunPattern(name)), ShellWord(packageArg(f)))
				testCount++
			}
		}
		for _, cap := range []struct {
			name  string
			count int
		}{{"test file revert", revertLeftOut}, {"test file test", testsLeftOut}} {
			if cap.count > 0 {
				noun := "lines were"
				if cap.count == 1 {
					noun = "line was"
				}
				fmt.Fprintf(&body, "\n%d more %s %s left out (ork lists at most %d).\n", cap.count, cap.name, noun, baseOverlayLimit)
			}
		}
		// A test-only change has no product change to revert, so the Check's own
		// mutation is offered instead (S697, adj 743).
		deletions := checkLineDeletions(checkBody)
		if len(deletions) > 0 {
			body.WriteString("\n" + mutationIntro + "\n\n" + strings.Join(e.mutationEntries(ctx, rec, tmpDir, deletions), "\n") + "\n")
		}
		// The implementer's (else the lead's) Mutation lines mark the Focused
		// tests they name and get their own overlays (S949, adj 904).
		reported, unparsed := parseReportedMutationsUncapped(e.mutationReport(rec))
		var focused []string
		focusedLeftOut := 0
		for _, f := range testFiles {
			if !filepath.IsLocal(f) {
				continue
			}
			source, err := baseRead(f)
			if err != nil && !notInBase(err) {
				continue
			}
			for _, name := range addedTestNames(rec.Worktree, f, source, err == nil) {
				if len(focused) >= baseOverlayLimit {
					focusedLeftOut++
					continue
				}
				line := fmt.Sprintf("- Focused test `%s` (`%s`): `go -C %s test -count=1 -run %s %s`", name, f, ShellWord(rec.Worktree), ShellWord(perTestRunPattern(name)), ShellWord(packageArg(f)))
				for _, m := range reported {
					if top, _, _ := strings.Cut(m.Test, "/"); m.Test == name || top == name {
						line += " Named in the implementer's mutation table: `" + (lineDeletion{path: m.Path, ranges: m.Ranges}).label() + "` deleted."
						break
					}
				}
				focused = append(focused, line)
			}
		}
		if len(focused) > 0 {
			body.WriteString("\n" + baseOverlayFocusedIntro + "\n\n" + strings.Join(focused, "\n") + "\n")
			if focusedLeftOut > 0 {
				noun := "lines were"
				if focusedLeftOut == 1 {
					noun = "line was"
				}
				fmt.Fprintf(&body, "\n%d more focused test %s left out (ork lists at most %d).\n", focusedLeftOut, noun, baseOverlayLimit)
			}
		}
		if distinct := distinctReportedMutations(reported); len(distinct) > 0 {
			body.WriteString("\n" + implementerMutationIntro + "\n\n" + strings.Join(e.implementerMutationEntries(ctx, rec, tmpDir, len(deletions)+1, distinct), "\n") + "\n")
		}
		if len(unparsed) > 0 {
			body.WriteString("\n" + implementerMutationUnparsedIntro + "\n\n")
			for _, line := range unparsed {
				body.WriteString("- " + line + "\n")
			}
		}
		body.WriteString("\n" + baseOverlayTestOnlyNote + "\n")
	}
	// S1270, adj 978: added tests that launch a fake subprocess and pass in
	// (0.00s) are listed, in test-only and product changes alike.
	if fast := e.fastFakeLines(ctx, rec, testFiles, addedOf); len(fast) > 0 {
		if body.Len() > 0 {
			body.WriteString("\n")
		}
		body.WriteString(baseOverlayFastFakeIntro + "\n\n" + strings.Join(fast, "\n") + "\n")
	}
	if len(otherFiles) > 0 {
		if body.Len() > 0 {
			body.WriteString("\n")
		}
		if dotNet {
			body.WriteString("A .NET slice has no overlay or revert command. To read the base version of any changed file, run `git -C " + ShellWord(rec.Worktree) + " show " + ShellWord(mergeBase) + ":PATH`. `git grep` is not available on the read-only list.\n")
		} else {
			guidance := "The overlays cover non-test Go files only; other changed files are not overlaid."
			if hasRevertedTests {
				guidance = "The overlays start with non-test Go files; changed test files named by vet may be reverted too. Other changed files are not overlaid."
			}
			body.WriteString(guidance + " To read the base version of any other changed file, run `git -C " + ShellWord(rec.Worktree) + " show " + ShellWord(mergeBase) + ":PATH`. `git grep` is not available on the read-only list.\n")
		}
	}
	return &BriefSection{Title: title, Body: strings.TrimRight(body.String(), "\n")}
}

// mutationReport is the text of the newest implementer report, else the newest
// lead report, whose Mutation lines the test-only Base overlays read (S949,
// adj 904). It is empty for an engine with no run.
func (e *Engine) mutationReport(rec runrec.Record) string {
	if e.run == nil {
		return ""
	}
	if _, text := e.latestReport(rec, RoleImplementer); text != "" {
		return text
	}
	_, text := e.latestReport(rec, RoleLead)
	return text
}

// overlayTest is a test function of a changed test file; guard is true when its
// doc comment carries baseOverlayGuardMarker (S682).
type overlayTest struct {
	name      string
	guard     bool
	readsFile bool
}

// readsFileWithOsReadFile reports whether a test function's body, including its
// function literals, calls os.ReadFile on a string literal naming base (S715).
// It does not typecheck: the call is the selector os.ReadFile with one
// argument. A call in a helper, a method or another function is not in body.
func readsFileWithOsReadFile(body *ast.BlockStmt, base string) bool {
	if body == nil {
		return false
	}
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || found || len(call.Args) != 1 {
			return !found
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "ReadFile" {
			return true
		}
		if x, ok := sel.X.(*ast.Ident); !ok || x.Name != "os" {
			return true
		}
		lit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		name, err := strconv.Unquote(lit.Value)
		found = err == nil && path.Clean(filepath.ToSlash(name)) == base
		return !found
	})
	return found
}

// guardMarked reports whether a doc comment holds the marker as a `//` line.
func guardMarked(doc *ast.CommentGroup) bool {
	if doc == nil {
		return false
	}
	for _, c := range doc.List {
		if text, ok := strings.CutPrefix(c.Text, "//"); ok && strings.TrimSpace(text) == baseOverlayGuardMarker {
			return true
		}
	}
	return false
}

// testNames reads only source declarations; unreadable or invalid files are
// advisory. base is the base name of the reverted file, which a test may read
// from disk (S715).
func testNames(worktree, file, base string) []overlayTest {
	if !filepath.IsLocal(file) {
		return nil
	}
	source, err := os.ReadFile(filepath.Join(worktree, filepath.FromSlash(file)))
	if err != nil {
		return nil
	}
	parsed, err := parser.ParseFile(token.NewFileSet(), file, source, parser.ParseComments)
	if err != nil {
		return nil
	}
	var names []overlayTest
	for _, decl := range parsed.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || !isRunTest(fn) {
			continue
		}
		names = append(names, overlayTest{name: fn.Name.Name, guard: guardMarked(fn.Doc), readsFile: readsFileWithOsReadFile(fn.Body, base)})
	}
	return names
}

func isRunTest(fn *ast.FuncDecl) bool {
	if fn.Recv != nil || fn.Type.Results.NumFields() != 0 || fn.Type.Params.NumFields() != 1 {
		return false
	}
	name := fn.Name.Name
	if !strings.HasPrefix(name, "Test") || name == "TestMain" {
		return false
	}
	r, _ := utf8.DecodeRuneInString(strings.TrimPrefix(name, "Test"))
	return !unicode.IsLower(r)
}

// addedTestNames lists run tests in source order that the base does not declare.
// Unreadable or invalid worktree source is advisory; invalid base source has no tests.
func addedTestNames(worktree, file, baseSource string, baseKnown bool) []string {
	if !filepath.IsLocal(file) {
		return nil
	}
	source, err := os.ReadFile(filepath.Join(worktree, filepath.FromSlash(file)))
	if err != nil {
		return nil
	}
	parsed, err := parser.ParseFile(token.NewFileSet(), file, source, 0)
	if err != nil {
		return nil
	}
	baseNames := make(map[string]bool)
	if baseKnown {
		if base, err := parser.ParseFile(token.NewFileSet(), file, baseSource, 0); err == nil {
			for _, decl := range base.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok && isRunTest(fn) {
					baseNames[fn.Name.Name] = true
				}
			}
		}
	}
	var names []string
	for _, decl := range parsed.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && isRunTest(fn) && !baseNames[fn.Name.Name] {
			names = append(names, fn.Name.Name)
		}
	}
	return names
}

// changedTestNames lists, in source order, the run tests of a worktree file whose
// body differs from the body of the same test in baseSource (S1180, adj 1294). Only
// the body text counts, so a changed doc comment does not. An unreadable or
// unparseable worktree file or base gives nil.
func changedTestNames(worktree, file, baseSource string) []string {
	if !filepath.IsLocal(file) {
		return nil
	}
	source, err := os.ReadFile(filepath.Join(worktree, filepath.FromSlash(file)))
	if err != nil {
		return nil
	}
	branchSet, baseSet := token.NewFileSet(), token.NewFileSet()
	parsed, err := parser.ParseFile(branchSet, file, source, 0)
	if err != nil {
		return nil
	}
	base, err := parser.ParseFile(baseSet, file, []byte(baseSource), 0)
	if err != nil {
		return nil
	}
	bodies := make(map[string]string)
	for _, decl := range base.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && isRunTest(fn) {
			bodies[fn.Name.Name] = funcBodyText([]byte(baseSource), baseSet, fn)
		}
	}
	var names []string
	for _, decl := range parsed.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || !isRunTest(fn) {
			continue
		}
		if old, ok := bodies[fn.Name.Name]; ok && old != funcBodyText(source, branchSet, fn) {
			names = append(names, fn.Name.Name)
		}
	}
	return names
}

// funcBodyText is the source text of a function's body, or "" when it has none.
func funcBodyText(src []byte, fset *token.FileSet, fn *ast.FuncDecl) string {
	if fn.Body == nil {
		return ""
	}
	return string(src[fset.Position(fn.Body.Pos()).Offset:fset.Position(fn.Body.End()).Offset])
}

// baseOverlayNarrowedNote says how many candidate tests an entry left out because
// the slice's Failing tests do not name them and their bodies match the base
// (adj 1294).
func baseOverlayNarrowedNote(n int) string {
	if n == 1 {
		return "  1 other test was left out: the slice's Failing tests do not name it, and its body matches the base."
	}
	return fmt.Sprintf("  %d other tests were left out: the slice's Failing tests do not name them, and their bodies match the base.", n)
}

// testHelper is a top-level function of a test file that a probe test in the
// same package can call (S675).
type testHelper struct {
	Name      string
	Line      int
	Signature string
}

// helperFuncs parses source and returns its top-level functions that are not
// methods and that go test does not run, in source order. A name that go test
// runs is Test, Benchmark, Fuzz or Example followed by no lowercase letter
// (this covers TestMain). init is left out because nothing can call it.
func helperFuncs(file string, source []byte) ([]testHelper, bool) {
	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, file, source, 0)
	if err != nil {
		return nil, false
	}
	var helpers []testHelper
	for _, decl := range parsed.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil {
			continue
		}
		name := fn.Name.Name
		if name == "init" {
			continue
		}
		if runsUnderGoTest(name) {
			continue
		}
		end := fn.End()
		if fn.Body != nil {
			end = fn.Body.Lbrace
		}
		text := string(source[fset.Position(fn.Pos()).Offset:fset.Position(end).Offset])
		signature := strings.NewReplacer("`", "'").Replace(strings.Join(strings.Fields(text), " "))
		helpers = append(helpers, testHelper{Name: name, Line: fset.Position(fn.Pos()).Line, Signature: signature})
	}
	return helpers, true
}

// testHelpers returns the helper functions of the worktree's test file that
// the base version of the file does not declare. baseKnown is false when the
// base has no such file, so every helper is new. Unreadable or unparseable
// files, and an unparseable base, give nil: the listing is advisory.
func testHelpers(worktree, file string, base []byte, baseKnown bool) []testHelper {
	if !filepath.IsLocal(file) {
		return nil
	}
	source, err := os.ReadFile(filepath.Join(worktree, filepath.FromSlash(file)))
	if err != nil {
		return nil
	}
	helpers, ok := helperFuncs(file, source)
	if !ok {
		return nil
	}
	if !baseKnown {
		return helpers
	}
	old, ok := helperFuncs(file, base)
	if !ok {
		return nil
	}
	declared := make(map[string]bool, len(old))
	for _, h := range old {
		declared[h.Name] = true
	}
	return slices.DeleteFunc(helpers, func(h testHelper) bool { return declared[h.Name] })
}

func perTestRunPattern(name string) string { return name }

func baseOverlayTrackingPath(p string) bool {
	return strings.HasPrefix(p, ".slicer/") || strings.HasPrefix(p, "landed-changed/")
}

// baseOverlayImporters reads direct module importers, including test imports.
// The process and its timeout are owned by clirun.Run; decoding opens no files.
func (e *Engine) baseOverlayImporters(ctx context.Context, rec runrec.Record) (map[string][]string, error) {
	result, err := clirun.Run(ctx, clirun.Call{
		Bin: e.d.goBin(), Args: []string{"-C", rec.Worktree, "list", "-e", "-json", "./..."},
		Timeout: baseOverlayVetTimeout,
	})
	if err != nil {
		return nil, err
	}
	type listedPackage struct {
		ImportPath                         string
		Module                             *struct{ Path string }
		Imports, TestImports, XTestImports []string
	}
	var packages []listedPackage
	args := make(map[string]string)
	decoder := json.NewDecoder(strings.NewReader(string(result.Stdout)))
	for {
		var pkg listedPackage
		if err := decoder.Decode(&pkg); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		if pkg.Module == nil {
			continue
		}
		arg := "."
		if pkg.ImportPath != pkg.Module.Path {
			arg = "./" + strings.TrimPrefix(pkg.ImportPath, pkg.Module.Path+"/")
		}
		args[pkg.ImportPath] = arg
		packages = append(packages, pkg)
	}
	importers := make(map[string][]string)
	for _, pkg := range packages {
		for _, imports := range [][]string{pkg.Imports, pkg.TestImports, pkg.XTestImports} {
			for _, imported := range imports {
				if arg, ok := args[imported]; ok && imported != pkg.ImportPath {
					importers[arg] = append(importers[arg], args[pkg.ImportPath])
				}
			}
		}
	}
	for pkg, values := range importers {
		slices.Sort(values)
		importers[pkg] = slices.Compact(values)
	}
	return importers, nil
}

// overlayPackagePasses annotates only completed, successful test runs. Any
// failure, including an unavailable tool or deadline, leaves the entry plain.
// It also returns how long the run took (S1684).
func (e *Engine) overlayPackagePasses(ctx context.Context, rec runrec.Record, overlayFile, pkg string, count int) (bool, time.Duration) {
	start := e.d.now()
	_, err := clirun.Run(ctx, clirun.Call{
		Bin: e.d.goBin(), Args: []string{"-C", rec.Worktree, "test", "-overlay", overlayFile, "-count=" + strconv.Itoa(count), pkg},
		Timeout: baseOverlayTestTimeout,
		Env:     NoEditorEnv(nil),
	})
	return err == nil, e.d.now().Sub(start)
}

// overlayVetOutput runs go vet with the overlay. failed is true only when vet
// exits non-zero; a vet that cannot start or finish reports false. The output
// is whole, stderr first, else stdout, and "go vet exit N" when both are empty.
func (e *Engine) overlayVetOutput(ctx context.Context, rec runrec.Record, overlayFile string, pkgs ...string) (output string, failed bool) {
	result, err := clirun.Run(ctx, clirun.Call{
		Bin: e.d.goBin(), Args: append([]string{"-C", rec.Worktree, "vet", "-overlay", overlayFile}, pkgs...),
		Timeout: baseOverlayVetTimeout,
	})
	var exit *clirun.ExitError
	if !errors.As(err, &exit) {
		return "", false
	}
	output = strings.TrimSpace(string(result.Stderr))
	if output == "" {
		output = strings.TrimSpace(string(result.Stdout))
	}
	if output == "" {
		output = fmt.Sprintf("go vet exit %d", result.ExitCode)
	}
	return output, true
}

// vetMessage is the short form of a vet output: its first three non-empty
// lines, each cut to 200 characters, joined on one line.
func vetMessage(output string) string {
	var lines []string
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		line = strings.ReplaceAll(line, "|", "/")
		runes := []rune(line)
		if len(runes) > 200 {
			line = string(runes[:200])
		}
		lines = append(lines, line)
		if len(lines) == 3 {
			break
		}
	}
	return strings.Join(lines, "; ")
}

// namedChangedFiles returns the entries of candidates (Go and test files) that
// a line of the vet output names, in candidate order. A line names a file with
// its relative path,
// "./" and that path, or the worktree path, each followed by ":". A file in
// the vetted package's directory dir is also named by its base name, bare or
// with "./". A form counts only at the start of the line or after a space, so
// another directory's file of the same name is not taken for it.
func namedChangedFiles(output, worktree string, candidates []string, dir string) []string {
	var named []string
	for _, p := range candidates {
		forms := []string{p, "./" + p, filepath.ToSlash(worktree) + "/" + p}
		if path.Dir(p) == dir {
			forms = append(forms, path.Base(p), "./"+path.Base(p))
		}
		for _, line := range strings.Split(output, "\n") {
			if namesForm(line, forms) {
				named = append(named, p)
				break
			}
		}
	}
	return named
}

// namesForm reports whether line holds any form followed by ":", with the
// character before it the start of the line or a space.
func namesForm(line string, forms []string) bool {
	for _, form := range forms {
		rest, offset := line, 0
		for {
			i := strings.Index(rest, form+":")
			if i < 0 {
				break
			}
			at := offset + i
			if at == 0 || line[at-1] == ' ' {
				return true
			}
			offset, rest = at+1, line[at+1:]
		}
	}
	return false
}

// writeRevCopy writes the copy of p at the revision rev (a commit or a tree)
// to dir/p unless rev lacks it. It returns whether p is new (rev lacks it) and
// the Replace key and value ("" for a new file; `go` reads "" as a file that
// does not exist). The base overlays use the
// merge base and dir tmpDir/base; the fix round overlays use a round's tree
// (S1421).
func (e *Engine) writeRevCopy(ctx context.Context, rec runrec.Record, dir, rev, p string) (isNew bool, key, replacement string, err error) {
	if !filepath.IsLocal(p) || path.IsAbs(p) {
		return false, "", "", fmt.Errorf("path %q is not a plain relative path", p)
	}
	content, err := e.gitRead(ctx, rec.Worktree, "show", rev+":"+p)
	switch {
	case err == nil:
		replacement = filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(replacement), 0o700); err != nil {
			return false, "", "", err
		}
		if err := os.WriteFile(replacement, []byte(content), 0o600); err != nil {
			return false, "", "", err
		}
	case notInBase(err):
		isNew = true
	default:
		return false, "", "", err
	}
	return isNew, overlayKey(rec.Worktree, p), replacement, nil
}

// overlayKey is the Replace key for the worktree file p. `go -C DIR` reads its
// working directory as the symlink-resolved path (macOS t.TempDir() is under
// /var, a link to /private/var), and go ignores an overlay key that matches no
// package file, so the key uses the resolved worktree path. The `go -C` path
// printed in a command stays as it is.
func overlayKey(worktree, p string) string {
	resolved, err := filepath.EvalSymlinks(worktree)
	if err != nil {
		resolved = worktree
	}
	return filepath.Join(resolved, filepath.FromSlash(p))
}

// writeSourceOverlay writes source to copyFile and an overlay file that maps
// key to that copy.
func writeSourceOverlay(overlayFile, key, copyFile string, source []byte) error {
	if err := os.MkdirAll(filepath.Dir(copyFile), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(copyFile, source, 0o600); err != nil {
		return err
	}
	return writeOverlayJSON(overlayFile, map[string]string{key: copyFile})
}

// writeOverlayJSON writes an overlay file holding the Replace map.
func writeOverlayJSON(file string, replace map[string]string) error {
	doc, err := json.Marshal(map[string]map[string]string{"Replace": replace})
	if err != nil {
		return err
	}
	return os.WriteFile(file, append(doc, '\n'), 0o600)
}

// notInBase reports whether err is git saying the path is absent from the
// commit, as against any other failure of `git show`.
func notInBase(err error) bool {
	var exit *clirun.ExitError
	if !errors.As(err, &exit) || exit.Result.ExitCode != 128 {
		return false
	}
	stderr := string(exit.Result.Stderr)
	return strings.Contains(stderr, "does not exist in") || strings.Contains(stderr, "exists on disk, but not in")
}

// checkTestCount is the largest -count above 1 that a `go test` command of the
// Check body (with or without -C DIR) runs pkg with, which a command naming
// ./... does for every package. It returns 1 when there is none, and at most
// baseOverlayMaxCount (S1693).
func checkTestCount(checkBody, pkg string) int {
	count := 1
	for _, c := range checkBodyCommands(checkBody) {
		words := strings.Fields(c.command)
		if len(words) < 2 || words[0] != "go" {
			continue
		}
		rest := words[1:]
		if rest[0] == "-C" && len(rest) >= 2 {
			rest = rest[2:]
		}
		if len(rest) == 0 || rest[0] != "test" {
			continue
		}
		named := false
		n := 1
		for _, w := range rest[1:] {
			if w == pkg || w == "./..." {
				named = true
			}
			if v, ok := strings.CutPrefix(w, "-count="); ok {
				if parsed, err := strconv.Atoi(v); err == nil && parsed > n {
					n = parsed
				}
			}
		}
		if named {
			count = max(count, n)
		}
	}
	return min(count, baseOverlayMaxCount)
}

// packageArg is the go package argument for the directory of file p.
func packageArg(p string) string {
	dir := path.Dir(p)
	if dir == "." {
		return "."
	}
	return "./" + dir
}
