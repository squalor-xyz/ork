// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/codemap"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// apiSubcommands lists the subcommands `ork api` accepts. ork's reviewer and UI
// briefs read this variable from the branch and its base to spot a new
// subcommand, which the installed ork lacks until the slice lands (S852).
var apiSubcommands = []string{"outline", "sym", "refs", "spec", "files", "changed", "moved", "tests", "config", "pyinspect", "color", "worktree", "run-split"}

// apiConfigKey matches a valid slicer config key: a letter or underscore
// followed by any number of letters, digits, underscores, or dots.
var apiConfigKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.]*$`)

// apiBuildRevision is the vcs.revision build setting of the running ork, or ""
// on any error or when the binary has none (S1045). Tests replace it.
var apiBuildRevision = func() string {
	path, err := os.Executable()
	if err != nil {
		return ""
	}
	info, err := readBuildInfo(strings.TrimSuffix(path, " (deleted)"))
	if err != nil || info == nil {
		return ""
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" {
			return s.Value
		}
	}
	return ""
}

// matchFlags is the repeatable --match of `ork api outline`: each --match
// appends its text (S1348).
type matchFlags []string

// String joins the texts with ", ".
func (m *matchFlags) String() string { return strings.Join(*m, ", ") }

// Set appends s.
func (m *matchFlags) Set(s string) error {
	*m = append(*m, s)
	return nil
}

// api is `ork api outline`, `ork api sym` (S811), `ork api refs` (S813,
// *proposed*), `ork api spec` (S805, adj 822), `ork api files` (S804,
// *proposed*), `ork api changed` (S812, *proposed*), `ork api moved` (S1803,
// adj 1195), `ork api tests` (S851, adj 867) and `ork api config`. Moved
// compares the removed and added lines of the branch's diff exactly and
// reports whether moved lines keep their order (adj 1196). `ork api config` (S983, adj 983) prints one
// slicer config value of the current directory's project and is read-only.
// `ork api pyinspect` (S1187) prints the signature and doc, or the source, of
// one Python standard library name through `python3 -I -c` with a fixed
// program; it prints at most 150 lines. `ork api color` (S1228, *proposed*)
// prints the HSL hue of hex colors and, with --against, each color's WCAG
// contrast ratio; it is pure Go and read-only. `ork api worktree SUB ARGS`
// (S1303, adj 1351) builds the worktree's cmd/ork into a temporary directory and
// runs `ork api SUB ARGS` with that binary; SUB is one read-only subcommand and
// the flags pass through. None dials the daemon. `ork api run-split CMD` (S1380,
// adj 1379, adj 1381) runs CMD in the worktree with no shell, only when the role's
// allowlist in ORK_ALLOWLIST admits the same command, and prints its stdout,
// stderr and exit code apart; it adds no allowlist entry and does not dial the daemon.
// All but tests and run-split are read-only apart from the stale-codemap
// note, which writes a marker file in TMPDIR to print once per checkout
// and build (S1919, *proposed*); tests runs `go test` and run-split runs
// CMD, so neither is read-only. Its --symlink-tmpdir (S2073, adj 1299) runs go test
// with TMPDIR set to a symlink that it makes and removes. Outline, sym, refs,
// files, changed, moved and tests print at most 150 lines. Spec prints the whole slice. Outline and refs accept --match
// to filter item names and enclosing names, respectively (S1076). Outline takes
// --match more than once and keeps the items whose name contains any of the
// texts; refs takes it once (S1348, *proposed*). Sym takes no --match and is
// narrowed by its PATH arguments (S1633). Outline, sym, refs and files
// first print codemapStaleNote, if any, to stdout, or to stderr with --json; it
// does not count against the 150-line cap (S1045, *proposed*). The note prints
// once per checkout and build in each TMPDIR, and on every call when no marker
// can be written (S1919, *proposed*).
func (a *App) api(ctx context.Context, o *output, args []string) int {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return apiUsage(o, "api needs a subcommand")
	}
	sub, rest := args[0], args[1:]
	if !slices.Contains(apiSubcommands, sub) {
		return apiUsage(o, fmt.Sprintf("unknown api subcommand %q", sub))
	}
	if sub == "worktree" {
		// Only the flags before SUB are parsed here: -h and --help print this block
		// (S1303), --json moves after SUB for the built binary, and any other flag
		// before SUB is a flag error. Flags after SUB pass through.
		lead := 0
		for lead < len(rest) && len(rest[lead]) > 1 && rest[lead][0] == '-' && rest[lead] != "--" {
			lead++
		}
		wflags := flag.NewFlagSet("api worktree", flag.ContinueOnError)
		var leadJSON bool
		wflags.BoolVar(&leadJSON, "json", false, "pass --json to the built binary")
		if _, err := parse(wflags, rest[:lead]); err != nil {
			return o.usage("api worktree: %v", err)
		}
		inner := rest[lead:]
		if len(inner) == 0 {
			return apiUsage(o, "api worktree needs a subcommand")
		}
		if !slices.Contains(apiWorktreeSubs, inner[0]) {
			return apiUsage(o, fmt.Sprintf("api worktree: %q is not a read-only subcommand it runs", inner[0]))
		}
		if leadJSON {
			inner = append(slices.Clone(inner), "--json")
		}
		root, err := a.getwd()
		if err != nil {
			return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
		}
		return a.apiWorktree(ctx, o, root, inner)
	}
	if sub == "run-split" {
		// Only the flags before CMD are parsed (S1380): the first word starts CMD,
		// and its own flags pass through. A -- ends the flags and is not CMD.
		lead := 0
		for lead < len(rest) && len(rest[lead]) > 1 && rest[lead][0] == '-' {
			lead++
			if rest[lead-1] == "--" {
				break
			}
		}
		// The root command sets o.json from a --json anywhere in the line. BoolVar
		// with the default false resets it, so only a --json before CMD counts and
		// the command's own --json passes through (S1380).
		rflags := flag.NewFlagSet("api run-split", flag.ContinueOnError)
		rflags.BoolVar(&o.json, "json", false, "print JSON")
		if _, err := parse(rflags, rest[:lead]); err != nil {
			return o.usage("api run-split: %v", err)
		}
		words := rest[lead:]
		if len(words) == 0 {
			return apiUsage(o, "api run-split needs a CMD")
		}
		root, err := a.getwd()
		if err != nil {
			return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
		}
		return a.apiRunSplit(ctx, o, root, words)
	}
	flags := flag.NewFlagSet("api "+sub, flag.ContinueOnError)
	flags.BoolVar(&o.json, "json", o.json, "print JSON")
	var match, testRun, colorAgainst, rootDir string
	var outlineMatch matchFlags
	var testCount int
	var testCIPath, testSymlinkTMPDIR, pySource, guards bool
	if sub == "pyinspect" {
		flags.BoolVar(&pySource, "source", false, "print the source instead of the doc")
	}
	if sub == "color" {
		flags.StringVar(&colorAgainst, "against", "", "print each color's contrast ratio against HEX")
	}
	if sub == "outline" {
		flags.Var(&outlineMatch, "match", "keep items whose name contains TEXT; repeat for more names")
	}
	if sub == "refs" {
		flags.StringVar(&match, "match", "", "keep uses whose enclosing name contains TEXT")
		flags.BoolVar(&guards, "guards", false, "list the if, case, for and range conditions that enclose each use")
	}
	if sub == "spec" || sub == "config" {
		flags.StringVar(&rootDir, "root", "", "read slicer from DIR, the worktree or a folder inside it (S2076)")
	}
	if sub == "tests" {
		flags.BoolVar(&testCIPath, "ci-path", false, "run go test with only Go, git and system basics on PATH")
		flags.BoolVar(&testSymlinkTMPDIR, "symlink-tmpdir", false, "run go test with TMPDIR set to a symlink")
		flags.StringVar(&testRun, "run", "", "run only the tests that match RE")
		flags.IntVar(&testCount, "count", 0, "run each test N times; 0 leaves -count out")
	}
	pos, err := parse(flags, rest)
	if err != nil {
		if sub == "sym" && err.Error() == "flag provided but not defined: -match" {
			return o.usage("api sym has no --match; to narrow it, give files or directories: ork api sym NAME PATH...")
		}
		if sub == "tests" && !errors.Is(err, flag.ErrHelp) {
			return apiUsage(o, "api tests: "+err.Error())
		}
		return o.usage("api "+sub+": %v", err)
	}
	if sub == "outline" && len(pos) != 1 {
		return apiUsage(o, "api outline takes one PATH")
	}
	if sub == "sym" && len(pos) < 1 {
		return apiUsage(o, "api sym needs a NAME")
	}
	if sub == "refs" && len(pos) < 1 {
		return apiUsage(o, "api refs needs a NAME or PKG.NAME")
	}
	if sub == "files" && len(pos) != 1 {
		if len(pos) == 0 {
			return apiUsage(o, "api files needs an ID")
		}
		return apiUsage(o, "api files takes one ID")
	}
	if sub == "spec" && len(pos) != 1 {
		return apiUsage(o, "api spec takes one ID")
	}
	if sub == "changed" && len(pos) != 0 {
		return apiUsage(o, "api changed takes no arguments")
	}
	if sub == "moved" && len(pos) != 0 {
		return apiUsage(o, "api moved takes no arguments")
	}
	if sub == "config" {
		if len(pos) != 1 {
			return apiUsage(o, "api config takes one KEY")
		}
		if !apiConfigKey.MatchString(pos[0]) {
			return apiUsage(o, fmt.Sprintf("api config: bad KEY %q", pos[0]))
		}
	}
	if sub == "pyinspect" {
		if len(pos) != 1 {
			return apiUsage(o, "api pyinspect takes one NAME")
		}
		if !apiPyName.MatchString(pos[0]) {
			return apiUsage(o, fmt.Sprintf("api pyinspect: bad NAME %q", pos[0]))
		}
	}
	if sub == "color" {
		if len(pos) == 0 {
			return apiUsage(o, "api color needs a HEX")
		}
		if len(pos) > apiColorMax {
			return apiUsage(o, fmt.Sprintf("api color takes at most %d HEX", apiColorMax))
		}
		for _, s := range pos {
			if _, ok := parseHexColor(s); !ok {
				return apiUsage(o, fmt.Sprintf("api color: bad HEX %q", s))
			}
		}
		if colorAgainst != "" {
			if _, ok := parseHexColor(colorAgainst); !ok {
				return apiUsage(o, fmt.Sprintf("api color: bad HEX %q", colorAgainst))
			}
		}
		return a.apiColor(o, pos, colorAgainst)
	}
	root, err := a.getwd()
	if err != nil {
		return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
	}
	if rootDir != "" {
		dir, ok := worktreeFolder(root, rootDir)
		if !ok {
			return apiUsage(o, fmt.Sprintf("api %s: --root %s is not the worktree or a folder inside it", sub, rootDir))
		}
		root = dir
	}
	if sub == "pyinspect" {
		return a.apiPyInspect(ctx, o, root, pos[0], pySource)
	}
	if sub == "spec" {
		return a.apiSpec(ctx, o, root, pos[0])
	}
	if sub == "changed" {
		return a.apiChanged(ctx, o, root)
	}
	if sub == "moved" {
		return a.apiMoved(ctx, o, root)
	}
	if sub == "config" {
		return a.apiConfig(ctx, o, root, pos[0])
	}
	if sub == "tests" {
		return a.apiTests(ctx, o, root, testRun, testCount, pos, testCIPath, testSymlinkTMPDIR)
	}
	note := a.codemapStaleNote(ctx, root)
	getenv := a.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	refsDir := getenv(refsDirEnv)
	cited := getenv(citedPathsEnv)
	// apiRoot returns the root and the shown prefix for paths: the refs dir
	// (adj 988), then the cited paths (S1135, adj 1273), else the working
	// directory. Shown makes the printed path absolute (adj 1023); under the
	// worktree it stays "" and the path stays relative.
	apiRoot := func(paths []string) (string, string) {
		if refsAPIRoot(refsDir, paths) {
			return refsDir, refsDir
		}
		if r := citedAPIRoot(cited, paths); r != "" {
			return r, r
		}
		return root, ""
	}
	var doc any
	var text string
	var code int
	switch sub {
	case "outline":
		base, shown := apiRoot(pos[:1])
		doc, text, code = codemap.OutlineValueShown(base, shown, pos[0], outlineMatch...)
	case "sym":
		base, shown := apiRoot(pos[1:])
		doc, text, code = codemap.SymValueShown(base, shown, pos[0], pos[1:])
	case "refs":
		base, shown := apiRoot(pos[1:])
		doc, text, code = codemap.RefsValueShown(base, shown, pos[0], pos[1:], match, guards)
	default:
		raw, err := (slicercli.Client{Bin: a.Tools.Slicer}).ShowRaw(ctx, root, pos[0])
		if err != nil {
			return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
		}
		doc, text, code = codemap.ResolveFiles(root, pos[0], filesBody(raw))
	}
	if note != "" && !claimCodemapNote(getenv("TMPDIR"), root, note) {
		note = ""
	}
	if o.json {
		fmt.Fprint(o.stderr, note)
	} else {
		fmt.Fprint(o.stdout, note)
	}
	if o.json && code == ExitOK && doc != nil {
		if c := o.printJSON(doc); c != ExitOK {
			return c
		}
		return ExitOK
	}
	fmt.Fprint(o.stdout, text)
	return code
}

// refsDirEnv names the run's refs dir. ork sets it for a Claude round that has
// one (S1111, adj 988); the daemon declares the same name.
const refsDirEnv = "ORK_REFS_DIR"

// citedPathsEnv names the paths the slice cites outside the worktree, one per
// line, in a Claude round's environment (S1135, adj 1273). The name is
// *proposed*; the daemon declares the same name.
const citedPathsEnv = "ORK_CITED_PATHS"

// refsAPIRoot reports whether `ork api outline`, `sym` or `refs` may read paths
// with refsDir as the root instead of the current directory (S1111, adj 988).
// It is true only when refsDir is an absolute, clean path to a directory, paths
// is not empty and every path is absolute and, once refsDir has its symlinks
// resolved and the path is cleaned, lies under refsDir. A symlink inside the
// refs dir that leaves it is refused later, by codemap.
func refsAPIRoot(refsDir string, paths []string) bool {
	if refsDir == "" || !filepath.IsAbs(refsDir) || refsDir != filepath.Clean(refsDir) || len(paths) == 0 {
		return false
	}
	if st, err := os.Stat(refsDir); err != nil || !st.IsDir() {
		return false
	}
	resolved, err := filepath.EvalSymlinks(refsDir)
	if err != nil {
		return false
	}
	for _, p := range paths {
		if !filepath.IsAbs(p) {
			return false
		}
		if !refsUnder(refsDir, p) && !refsUnder(resolved, p) {
			return false
		}
	}
	return true
}

// refsUnder reports whether the cleaned path lies under root, as codemap's
// inside does.
func refsUnder(root, path string) bool {
	rel, err := filepath.Rel(root, filepath.Clean(path))
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// citedAPIRoot returns the root `ork api outline`, `sym` or `refs` reads paths
// under when the cited paths cover every one of them (S1135, adj 1273), or ""
// for the working directory. cited is the ORK_CITED_PATHS value, one path per
// line. Every path must be absolute, and all of them must share one root: a
// cited dir covers itself and every path under it and is the root; a cited
// file covers only itself and its parent is the root, the parent of its target
// when it is a symlink. An entry that is not absolute and clean, or that cannot
// be stat'ed, covers nothing.
func citedAPIRoot(cited string, paths []string) string {
	if cited == "" || len(paths) == 0 {
		return ""
	}
	var roots []string
	for i, p := range paths {
		if !filepath.IsAbs(p) {
			return ""
		}
		found := citedRoots(cited, filepath.Clean(p))
		if i == 0 {
			roots = found
		} else {
			roots = slices.DeleteFunc(roots, func(r string) bool { return !slices.Contains(found, r) })
		}
		if len(roots) == 0 {
			return ""
		}
	}
	return roots[0]
}

// citedRoots returns each root that a cited entry gives the cleaned path, in
// the order of cited. citedAPIRoot keeps the roots every path shares.
func citedRoots(cited, path string) []string {
	var roots []string
	for _, entry := range strings.Split(cited, "\n") {
		if !filepath.IsAbs(entry) || entry != filepath.Clean(entry) {
			continue
		}
		st, err := os.Stat(entry)
		if err != nil {
			continue
		}
		if st.IsDir() {
			if refsUnder(entry, path) {
				roots = append(roots, entry)
			}
			continue
		}
		if path != entry {
			continue
		}
		target := entry
		if resolved, err := filepath.EvalSymlinks(entry); err == nil {
			target = resolved
		}
		roots = append(roots, filepath.Dir(target))
	}
	return roots
}

// codemapStaleNote is the note `ork api outline`, `sym`, `refs` and `files`
// print first when root has internal/codemap and `git diff --quiet REV --
// internal/codemap` exits 1 there, REV being the commit the running ork was
// built at (S1045, *proposed*). Uncommitted changes count. No build commit, a
// commit the checkout lacks, or any other git result gives "".
func (a *App) codemapStaleNote(ctx context.Context, root string) string {
	if st, err := os.Stat(filepath.Join(root, "internal", "codemap")); err != nil || !st.IsDir() {
		return ""
	}
	rev := apiBuildRevision()
	if rev == "" {
		return ""
	}
	git := a.Tools.Git
	if git == "" {
		git = "git"
	}
	_, err := clirun.Run(ctx, clirun.Call{Bin: git, Args: []string{"diff", "--quiet", rev, "--", "internal/codemap"}, Dir: root, Timeout: versionTimeout})
	var ee *clirun.ExitError
	if !errors.As(err, &ee) || ee.Result.ExitCode != 1 {
		return ""
	}
	short := rev
	if len(short) > 12 {
		short = short[:12]
	}
	return "Note: this ork was built at " + short + ", and internal/codemap here differs from that commit, so this output may not show this checkout's codemap changes; read the code for them.\n"
}

// claimCodemapNote reports whether this call should print note. It creates a
// marker in tmp keyed by root and note, so the note prints once per checkout
// and build in each temp directory (adj 1628). A non-absolute tmp, or any
// error other than the marker already existing, reports true, so the note
// never hides when no marker can be recorded.
func claimCodemapNote(tmp, root, note string) bool {
	if !filepath.IsAbs(tmp) {
		return true
	}
	sum := sha256.Sum256([]byte(root + "\x00" + note))
	f, err := os.OpenFile(filepath.Join(tmp, "ork-codemap-note-"+hex.EncodeToString(sum[:])[:16]), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return !errors.Is(err, fs.ErrExist)
	}
	_ = f.Close()
	return true
}

// filesBody is the Files section of `slicer show --json --lean`, matched
// without regard to the heading's case, as sliceChecklistSections reads a
// section.
func filesBody(raw []byte) string {
	var detail struct {
		Slice struct {
			Sections []struct{ Heading, Body string }
		}
	}
	if json.Unmarshal(raw, &detail) != nil {
		return ""
	}
	body := ""
	for _, s := range detail.Slice.Sections {
		if strings.EqualFold(s.Heading, "Files") {
			body = s.Body
		}
	}
	return body
}

// apiSpec is `ork api spec ID [--root DIR]`. It reads the slice and the status of every
// adj key it cites, and it does not dial the daemon (S805, adj 822).
func (a *App) apiSpec(ctx context.Context, o *output, root, id string) int {
	raw, err := (slicercli.Client{Bin: a.Tools.Slicer}).ShowRaw(ctx, root, id)
	if err != nil {
		return o.failErr(err)
	}
	check := engine.SkipUnknownAreas(ctx, adjcli.Client{Bin: a.Tools.Adj}, root, engine.SkipConfigKeys(ctx, slicercli.Client{Bin: a.Tools.Slicer}, root, engine.SkipCodeNames(root, func(key string) (string, *adjcli.Record, error) {
		return (adjcli.Client{Bin: a.Tools.Adj}).CheckRecord(ctx, runrec.Writer{}, root, key)
	})))
	show := func(n int) (*adjcli.Record, error) {
		return (adjcli.Client{Bin: a.Tools.Adj}).Show(ctx, root, n)
	}
	// S1629 (*proposed*): no .adjudicate.json means no decision log, so no
	// lookup runs. Any other stat error keeps the lookups.
	var reads []engine.SpecDependencyReads
	if _, err := os.Stat(filepath.Join(root, ".adjudicate.json")); errors.Is(err, os.ErrNotExist) {
		check, show = nil, nil
	} else {
		// The dependency-decision reads (S1184, adj 1298) run only with the lookups.
		reads = []engine.SpecDependencyReads{engine.NewSpecDependencyReads(ctx, adjcli.Client{Bin: a.Tools.Adj}, slicercli.Client{Bin: a.Tools.Slicer}, root)}
	}
	if o.json {
		view, err := engine.SpecViewOf(raw, check, show, reads...)
		if err != nil {
			return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
		}
		return o.printJSON(view)
	}
	text, err := engine.SpecText(root, raw, check, show, reads...)
	if err != nil {
		return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
	}
	fmt.Fprint(o.stdout, text)
	return ExitOK
}

// apiChanged is `ork api changed`. It reads the working tree with git and does
// not dial the daemon (S812, adj 838, *proposed*).
func (a *App) apiChanged(ctx context.Context, o *output, root string) int {
	g, code := a.readChangedGit(ctx, o, root)
	if code != ExitOK {
		return code
	}
	doc, text, code := codemap.Changed(ctx, codemap.ChangedInput{
		Root: root, Git: a.gitBin(), Timeout: versionTimeout,
		Base: g.base, MergeBase: g.mergeBase, Diff: g.diff, Untracked: g.untracked,
	})
	if o.json && code == ExitOK {
		return o.printJSON(doc)
	}
	fmt.Fprint(o.stdout, text)
	return code
}

// changedGit is what `ork api changed` and `ork api moved` read from git: the
// main checkout's branch, its merge-base with HEAD, the diff of the working
// tree against that merge-base and the untracked files (S1803).
type changedGit struct {
	base, mergeBase, diff string
	untracked             []string
}

// gitBin is the git binary, "git" unless a test sets Tools.Git.
func (a *App) gitBin() string {
	if a.Tools.Git == "" {
		return "git"
	}
	return a.Tools.Git
}

// readChangedGit runs the git steps of `ork api changed` and `ork api moved`.
// A failed git call prints its message to o and returns ExitFailure, and so
// does a main checkout that is not on a branch.
func (a *App) readChangedGit(ctx context.Context, o *output, root string) (changedGit, int) {
	git := a.gitBin()
	run := func(label string, args ...string) (string, int) {
		res, err := clirun.Run(ctx, clirun.Call{Bin: git, Args: args, Dir: root, Timeout: versionTimeout})
		if err != nil {
			fmt.Fprintf(o.stdout, "git %s: %s\n", label, err)
			return "", ExitFailure
		}
		return string(res.Stdout), ExitOK
	}
	wt, code := run("worktree list", "worktree", "list", "--porcelain")
	if code != ExitOK {
		return changedGit{}, ExitFailure
	}
	base, ok := mainCheckoutBranch(wt)
	if !ok {
		fmt.Fprint(o.stdout, "the main checkout is not on a branch\n")
		return changedGit{}, ExitFailure
	}
	mb, code := run("merge-base", "merge-base", base, "HEAD")
	if code != ExitOK {
		return changedGit{}, ExitFailure
	}
	sha := strings.TrimSpace(mb)
	diff, code := run("diff", "diff", "-U0", "--no-renames", "--no-relative", sha)
	if code != ExitOK {
		return changedGit{}, ExitFailure
	}
	ls, code := run("ls-files", "ls-files", "--others", "--exclude-standard", "-z", "--full-name")
	if code != ExitOK {
		return changedGit{}, ExitFailure
	}
	return changedGit{base: base, mergeBase: sha, diff: diff, untracked: splitNUL(ls)}, ExitOK
}

// mainCheckoutBranch is the branch of the first `git worktree list --porcelain`
// record, which is the main checkout. detached, and any record with no
// refs/heads line, is not a branch.
func mainCheckoutBranch(porcelain string) (string, bool) {
	rec := porcelain
	if i := strings.Index(porcelain, "\n\n"); i >= 0 {
		rec = porcelain[:i]
	}
	for _, line := range strings.Split(rec, "\n") {
		rest, ok := strings.CutPrefix(line, "branch ")
		if !ok {
			continue
		}
		name, ok := strings.CutPrefix(rest, "refs/heads/")
		if !ok || name == "" {
			return "", false
		}
		return name, true
	}
	return "", false
}

// worktreeFolder is dir as an absolute path when it is the worktree or a folder
// inside it (S2076). Symlinks are resolved before the check, so a link out of
// the worktree and a path with .. that leaves it are both refused.
func worktreeFolder(worktree, dir string) (string, bool) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", false
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", false
	}
	wt, err := filepath.EvalSymlinks(worktree)
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(wt, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return abs, true
}

func splitNUL(s string) []string {
	if s == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(s, "\x00") {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// apiUsage reports an argument error. With --json it is the same error object
// as every other command. Otherwise it is an ork: line, then the group usage.
func apiUsage(o *output, msg string) int {
	if o.json {
		return o.usage("%s", msg)
	}
	text, ok := commandUsage([]string{"api"})
	if !ok {
		return o.usage("unknown command %q", "api")
	}
	fmt.Fprintf(o.stderr, "ork: %s\n%s", msg, text)
	return ExitUsage
}

// apiConfig is `ork api config KEY [--root DIR]`. It reads one slicer config value
// and prints it (S983, adj 983).
func (a *App) apiConfig(ctx context.Context, o *output, root, key string) int {
	val, err := (slicercli.Client{Bin: a.Tools.Slicer}).ConfigValue(ctx, root, key)
	if err != nil {
		return o.fail(ExitFailure, ipc.CodeInternal, err.Error())
	}
	if o.json {
		return o.printJSON(map[string]any{"key": key, "value": json.RawMessage(val)})
	}
	// Print a human-readable value: a JSON string unquoted, any other value
	// (null included, which would decode to "") as compact JSON.
	var s string
	if t := bytes.TrimSpace(val); len(t) > 0 && t[0] == '"' && json.Unmarshal(t, &s) == nil {
		fmt.Fprintln(o.stdout, s)
	} else {
		var buf bytes.Buffer
		json.Compact(&buf, val)
		fmt.Fprintln(o.stdout, buf.String())
	}
	return ExitOK
}
