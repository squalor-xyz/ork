// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// noAdjBody is the body text appended to spec check briefs when a project has
// no adj decision log (S1106).
const noAdjBody = "This project has no adj decision log, so adj commands fail here: do not run adj check, adj show or any other adj command. Report a question without looking up existing decisions, and leave out its Decision key line."

// SpecQuestion is one open question of a spec check: the parsed block, its
// optional adj decision key and the block as the role wrote it.
type SpecQuestion struct {
	Previous string         `json:"previous,omitempty"` // stale adj answer shown with this question
	Ask      *OwnerQuestion `json:"ask"`
	Key      string         `json:"key,omitempty"`
	Text     string         `json:"text"`
}

// SpecVerdict is the spec check's answer for one slice: ready, or the
// questions the owner must answer first, either with optional findings.
type SpecVerdict struct {
	Item      string         `json:"item"`
	Ready     bool           `json:"ready"`
	Questions []SpecQuestion `json:"questions,omitempty"`
	Findings  []string       `json:"findings,omitempty"` // non-question findings of a slice, under Ready or its question blocks (S893, S1598)
}

// SpecCheckConfig describes one spec check: a batch of slices, checked in one
// read-only pass of the spec-check row's chain (adj 164, roles.spec-check).
type SpecCheckConfig struct {
	LocalItems []string // items whose planned implementer is local
	ledger     *specLedger
	Project    registry.Project
	Items      []string
	Lineup     []runrec.LineupEntry // the spec check row, then its fallbacks
	Dir        string               // holds the role's temp directory and its report; the caller owns it
}

// SpecCheckResult holds a verdict for each item, in the order of the config,
// and the fingerprint of the spec each verdict was made against.
type SpecCheckResult struct {
	Orientations map[string]string // bounded packs keyed by item
	Verdicts     []SpecVerdict
	Specs        map[string]string
	OwnerNeeded  string
}

// ErrNoSpec is the error of SpecFingerprint for an item that has no slice
// spec, so a caller can tell it from a read failure (S283, *proposed*).
var ErrNoSpec = errors.New("the item has no slice spec")

// SpecFingerprint identifies the spec in the output of `slicer show ID --json
// --lean`: its slice object alone, so a change of status or claim does not
// make a checked spec look new.
func SpecFingerprint(raw []byte) (string, error) {
	var out struct {
		Slice json.RawMessage `json:"slice"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("slicer show: %w", err)
	}
	if len(bytes.TrimSpace(out.Slice)) == 0 || string(bytes.TrimSpace(out.Slice)) == "null" {
		return "", ErrNoSpec
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, out.Slice); err != nil {
		return "", err
	}
	sum := sha256.Sum256(compact.Bytes())
	return hex.EncodeToString(sum[:]), nil
}

// gitStatusAt is the read-only fingerprint of a directory (role.readonly-
// fingerprint): `git status --porcelain -- .` includes only paths under dir,
// including its own tracking files when they are visible to git status.
func gitStatusAt(ctx context.Context, d Deps, dir string) (string, error) {
	res, err := clirun.Run(ctx, clirun.Call{Bin: d.gitBin(), Args: []string{"-C", dir, "status", "--porcelain", "--", "."}, Timeout: 30 * time.Second})
	if err != nil {
		return "", fmt.Errorf("git status: %w", err)
	}
	return string(res.Stdout), nil
}

// specStatusAt is the spec check's fingerprint: gitStatusAt without the
// project's own .slicer/ (adj 476, specs.readonly-tracking-change = ignore,
// which narrows adj 28) and without the project's adj store folder (S933,
// adj 901, specs.readonly-adj-and-head-change = both). Another session may
// file or edit a slice, or record a decision, in the project while the role
// runs, and the role is not to blame for that. A .slicer/ elsewhere in the
// tree stays in. tracking holds those folders relative to the repository
// root (trackingPrefixes), because porcelain paths are relative to it.
func specStatusAt(ctx context.Context, d Deps, dir string, tracking []string) (string, error) {
	status, err := gitStatusAt(ctx, d, dir)
	if err != nil {
		return "", err
	}
	return withoutTrackingLines(status, tracking), nil
}

// withoutTrackingLines is the porcelain status without the lines of the paths
// under one of the tracking folders (trackingPrefixes). A spec draft compares
// its status the same way after a tracking-only move of HEAD (S1474).
func withoutTrackingLines(status string, tracking []string) string {
	var kept strings.Builder
	for _, line := range strings.SplitAfter(status, "\n") {
		if len(line) > 3 && hasAnyPrefix(line[3:], tracking) {
			continue
		}
		kept.WriteString(line)
	}
	return kept.String()
}

// trackingPrefixes is the project's tracking folders relative to the
// repository root: prefix (projectPrefixWith) + ".slicer/", and the adj store
// folder that P's .adjudicate.json names, when it names one.
func trackingPrefixes(P, prefix string) ([]string, error) {
	prefixes := []string{prefix + ".slicer/"}
	store, err := adjStore(P)
	if err != nil {
		return nil, err
	}
	if store != "" {
		prefixes = append(prefixes, prefix+store+"/")
	}
	return prefixes, nil
}

func hasAnyPrefix(s string, prefixes []string) bool {
	return slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(s, p) })
}

// trackingOnlyMove reports whether every path the commits from..to changed
// starts with one of prefixes (trackingPrefixes). Both are relative to the
// repository root. --no-renames lists both sides of a rename, so a file moved
// into a tracking folder still counts its old path.
func trackingOnlyMove(ctx context.Context, d Deps, root string, prefixes []string, from, to string) (bool, error) {
	res, err := clirun.Run(ctx, clirun.Call{Bin: d.gitBin(), Args: []string{"-C", root, "diff", "--name-only", "--no-renames", from, to}, Timeout: 30 * time.Second})
	if err != nil {
		return false, fmt.Errorf("git diff: %w", err)
	}
	for _, p := range strings.Split(string(res.Stdout), "\n") {
		if p = strings.TrimSpace(p); p != "" && !hasAnyPrefix(p, prefixes) {
			return false, nil
		}
	}
	return true, nil
}

// specHeadMoveIgnored reports whether a spec check may go on after HEAD moved
// from head to afterHead (S933, adj 901): the new commits touch only the
// project's tracking files, and no checked item's spec differs from the one
// it was checked against (fps, from SpecFingerprint). Any error says no.
func specHeadMoveIgnored(ctx context.Context, d Deps, root string, prefixes []string, head, afterHead string, items []string, fps map[string]string) bool {
	only, err := trackingOnlyMove(ctx, d, root, prefixes, head, afterHead)
	if err != nil || !only {
		return false
	}
	for _, id := range items {
		raw, err := d.Slicer.ShowRaw(ctx, root, id)
		if err != nil {
			return false
		}
		fp, err := SpecFingerprint(raw)
		if err != nil || fp != fps[id] {
			return false
		}
	}
	return true
}

// statusChangedPaths lists the path of every porcelain line that is in one of
// the two fingerprints and not in the other, sorted and without repeats. A path
// whose status code changed is listed once.
func statusChangedPaths(before, after string) []string {
	lines := func(s string) map[string]bool {
		m := map[string]bool{}
		for _, line := range strings.Split(s, "\n") {
			if line != "" {
				m[line] = true
			}
		}
		return m
	}
	b, a := lines(before), lines(after)
	seen := map[string]bool{}
	var paths []string
	for _, side := range []struct{ from, other map[string]bool }{{b, a}, {a, b}} {
		for line := range side.from {
			if side.other[line] {
				continue
			}
			path := line
			if len(line) > 3 {
				path = line[3:]
			}
			if !seen[path] {
				seen[path] = true
				paths = append(paths, path)
			}
		}
	}
	slices.Sort(paths)
	return paths
}

// treeChangedError is base followed by ": changed PATH, PATH": the paths whose
// status changed between the two fingerprints, at most five and then "and N
// more". It wraps base. With no path to name it is base.
func treeChangedError(base error, before, after string) error {
	paths := statusChangedPaths(before, after)
	if len(paths) == 0 {
		return base
	}
	const most = 5
	more := ""
	if len(paths) > most {
		more = fmt.Sprintf(" and %d more", len(paths)-most)
		paths = paths[:most]
	}
	return fmt.Errorf("%w: changed %s%s", base, strings.Join(paths, ", "), more)
}

var errSpecTreeChanged = errors.New("spec-check changed the tree, and it is a read-only role")
var errSpecMainMoved = errors.New("main moved during the spec check")
var errSpecStatusChanged = errors.New("the main checkout changed outside the check")

// SpecCheckRetryError retains the failure and tells clients that the automatic
// retry has been used. It unwraps so callers can still inspect a ShapeError.
// Resumed says that the check's own session was also resumed once with the
// error before it gave up (S266, *proposed*).
type SpecCheckRetryError struct {
	First, Cause error
	Items        []string
	Resumed      bool
}

func (e *SpecCheckRetryError) Unwrap() error { return e.Cause }
func (e *SpecCheckRetryError) Error() string {
	items := strings.Join(e.Items, ", ")
	const safe = "Check again; the check changes nothing, so a rerun is safe."
	if errors.Is(e.First, errSpecMainMoved) && errors.Is(e.Cause, errSpecMainMoved) {
		return fmt.Sprintf("main moved during the check of %s and again on its retry. %s", items, safe)
	}
	if errors.Is(e.First, errSpecStatusChanged) && errors.Is(e.Cause, errSpecStatusChanged) {
		return fmt.Sprintf("the main checkout changed outside the check of %s and again on its retry. %s", items, safe)
	}
	// No "spec check" here: the CLI prefixes "spec check failed: ".
	var denied *specDenialError
	hint := ""
	if errors.As(e.Cause, &denied) {
		hint = " (the role kept using a denied command, such as a pipe)"
	}
	if e.Resumed {
		return fmt.Sprintf("%s failed again after ork gave the role its error once: %v%s. %s", items, e.Cause, hint, safe)
	}
	return fmt.Sprintf("%s failed again on its automatic retry: %v%s. %s", items, e.Cause, hint, safe)
}

// specDenialError is a spec check round that ended with denied commands.
type specDenialError struct{ text string }

func (e *specDenialError) Error() string { return "permission denied: " + e.text }

type specLedger struct {
	current   int
	exhausted map[string]bool
	run       string
	contract  *slicercli.RelayContract
	writer    runrec.Writer
	// resumed is set once the check has resumed its session with an error
	// (S266, *proposed*). It does so once for the whole check, however many
	// times the check starts over; first is the error that earned the resume.
	resumed bool
	first   error
	// failed counts the reports kept for a shape failure (S494); it numbers
	// the files spec-check-failed-N.md.
	failed int
}

// specShapeKept is a ShapeError that says where its report was kept and how
// the offending sections begin (S494). It unwraps to the ShapeError.
type specShapeKept struct {
	Cause *ShapeError
	Path  string
	Heads []string // `ID begins "first line"`, one for each offending section
}

func (e *specShapeKept) Unwrap() error { return e.Cause }
func (e *specShapeKept) Error() string {
	msg := e.Cause.Error()
	if len(e.Heads) > 0 {
		msg += " (" + strings.Join(e.Heads, "; ") + ")"
	}
	return msg + " [report kept in " + e.Path + "]"
}

// removeFailedSpecReports deletes the spec-check-failed-N.md files of dir.
func removeFailedSpecReports(dir string) {
	old, _ := filepath.Glob(filepath.Join(dir, "spec-check-failed-*.md"))
	for _, p := range old {
		os.Remove(p)
	}
}

// keepFailedSpecReport copies a report that failed its shape to
// spec-check-failed-N.md in the check's directory and returns err with the
// path and the first line of each offending section. When the copy fails, err
// comes back as it was.
func keepFailedSpecReport(cfg SpecCheckConfig, text string, err error) error {
	var shape *ShapeError
	if !errors.As(err, &shape) {
		return err
	}
	path := filepath.Join(cfg.Dir, fmt.Sprintf("spec-check-failed-%d.md", cfg.ledger.failed+1))
	if werr := os.WriteFile(path, []byte(text), 0600); werr != nil {
		return err
	}
	cfg.ledger.failed++
	kept := &specShapeKept{Cause: shape, Path: path}
	clean, _ := splitToolFeedback("", text)
	for _, id := range cfg.Items {
		if !slices.ContainsFunc(shape.Problems, func(p string) bool { return strings.HasPrefix(p, id+": write Ready") }) {
			continue
		}
		body, _ := section(clean, "## Slice "+id)
		first, _, _ := strings.Cut(strings.TrimSpace(body), "\n")
		if r := []rune(strings.TrimSpace(first)); len(r) > 120 {
			first = string(r[:117]) + "..."
		}
		kept.Heads = append(kept.Heads, fmt.Sprintf("%s begins %q", id, strings.TrimSpace(first)))
	}
	return kept
}

// RunSpecCheck checks every item read-only and returns its verdict. A change
// inside the role with HEAD unchanged stops the check. A malformed report or a
// denied command resumes the role's own session once with the error and the
// expected forms (S266, *proposed*). A moving HEAD or a status change outside
// the role gets one retry with fresh specs; so does a malformed report that
// could not be resumed. A second failure says that the retry has already been
// used and that checking again is safe.
func RunSpecCheck(ctx context.Context, d Deps, cfg SpecCheckConfig) (result *SpecCheckResult, finalErr error) {
	if len(cfg.Items) == 0 {
		return nil, errors.New("spec check needs items")
	}
	contract, err := d.Slicer.RelayContract(ctx, cfg.Project.Path)
	if err != nil {
		return nil, fmt.Errorf("slicer ai relay --json: %w", err)
	}
	removeFailedSpecReports(cfg.Dir) // a new check starts with no failed report of an old one (S494)
	cfg.ledger = &specLedger{contract: contract, exhausted: map[string]bool{}, writer: runrec.Writer{Now: d.now, Sleep: d.Sleep, Backoff: d.Backoff}}
	if run, err := d.Slicer.RelayBegin(ctx, cfg.ledger.writer, cfg.Project.Path, cfg.Project.Path, cfg.Items...); err == nil {
		cfg.ledger.run = run.ID
	}
	defer func() {
		if cfg.ledger.run != "" {
			outcome, close := "pass", "done"
			if finalErr != nil {
				outcome, close = "stopped", "fail"
			}
			d.Slicer.RelayEnd(context.WithoutCancel(ctx), cfg.ledger.writer, cfg.Project.Path, cfg.ledger.run, outcome, close)
		}
	}()

	var first error
	for attempt := 0; ; attempt++ {
		res, err := runSpecCheckOnce(ctx, d, cfg)
		var shape *ShapeError
		var denied *specDenialError
		isShape, isDenied := errors.As(err, &shape), errors.As(err, &denied)
		// A shape error after the session was resumed once is final: the
		// resume was the retry.
		if attempt == 0 && ctx.Err() == nil && (errors.Is(err, errSpecMainMoved) || errors.Is(err, errSpecStatusChanged) || isShape && !cfg.ledger.resumed) {
			first = err
			continue
		}
		if err != nil && ctx.Err() == nil && (attempt > 0 || cfg.ledger.resumed && (isShape || isDenied)) {
			if first == nil {
				first = cfg.ledger.first
			}
			return nil, &SpecCheckRetryError{First: first, Cause: err, Items: cfg.Items, Resumed: cfg.ledger.resumed}
		}
		return res, err
	}
}

func specHeadAt(ctx context.Context, d Deps, root string) (string, error) {
	res, err := clirun.Run(ctx, clirun.Call{Bin: d.gitBin(), Args: []string{"-C", root, "rev-parse", "HEAD"}, Timeout: 30 * time.Second})
	if err != nil {
		return "", fmt.Errorf("spec check HEAD: %w", err)
	}
	return strings.TrimSpace(string(res.Stdout)), nil
}

func runSpecCheckOnce(ctx context.Context, d Deps, cfg SpecCheckConfig) (*SpecCheckResult, error) {
	if len(cfg.Items) == 0 {
		return nil, errors.New("spec check needs items")
	}
	if len(cfg.Lineup) == 0 {
		return nil, errors.New("the lineup has no spec-check row")
	}
	if d.Runner == nil {
		return nil, errors.New("spec check needs a runner")
	}
	perm, err := ResolvePermission(cfg.Project, RoleSpecCheck)
	if err != nil {
		return nil, err
	}
	root := cfg.Project.Path
	implementerPerm, err := ResolvePermission(cfg.Project, RoleImplementer)
	if err != nil {
		return nil, err
	}
	head, err := specHeadAt(ctx, d, root)
	if err != nil {
		return nil, err
	}
	prefix, err := projectPrefixWith(ctx, d.gitBin(), root)
	if err != nil {
		return nil, fmt.Errorf("read-only fingerprint: %w", err)
	}
	tracking, err := trackingPrefixes(root, prefix)
	if err != nil {
		return nil, fmt.Errorf("read-only fingerprint: %w", err)
	}
	baseline, err := specStatusAt(ctx, d, root, tracking)
	if err != nil {
		return nil, fmt.Errorf("read-only fingerprint: %w", err)
	}
	specs := map[string]string{}
	specFPs := map[string]string{} // the spec part of specs, for a tracking-only HEAD move (S933)
	var noteBody strings.Builder
	var raws []string
	var citedRaws [][]byte
	vendorLines := map[string][]string{}
	resumeLines := map[string][]string{}
	anchorLines := map[string][]string{}
	absLines := map[string][]string{}
	renderLines := map[string][]string{}
	changedLines := map[string][]string{}
	ignoredLines := map[string][]string{}
	driftLines := map[string][]string{}
	newLines := map[string][]string{}
	testLines := map[string][]string{}
	baseLines := map[string][]string{}
	promptLines := map[string][]string{}
	seqLines := map[string][]string{}
	callLines := map[string][]string{}
	hashLines := map[string][]string{}
	diffLines := map[string][]string{}
	fakedLines := map[string][]string{}
	fieldLines := map[string][]string{}
	wireLines := map[string][]string{}
	stateLines := map[string][]string{}
	bareLines := map[string][]string{}
	fixtureLines := map[string][]string{}
	fixturePathLines := map[string][]string{}
	renderBodyLines := map[string][]string{}
	deletedLines := map[string][]string{}
	helperLines := map[string][]string{}
	editedLines := map[string][]string{}
	editedConstLines := map[string][]string{}
	outsideTestLines := map[string][]string{}
	addedRoleLines := map[string][]string{}
	suffixLines := map[string][]string{}
	templateLines := map[string][]string{}
	renderFixtureLines := map[string][]string{}
	rewriteLines := map[string][]string{}
	missingLines := map[string][]string{}
	changelogLines := map[string][]string{}
	changelogOn := changelogRequired(ctx, d, root)
	for _, id := range cfg.Items {
		raw, err := d.Slicer.ShowRaw(ctx, root, id)
		if err != nil {
			return nil, fmt.Errorf("slicer show %s: %w", id, err)
		}
		fp, err := SpecFingerprint(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
		notes, err := SpecNotesAfterWrite(ctx, d, root, id, raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
		specs[id] = specFingerprintNotes(fp, notes)
		specFPs[id] = fp
		if len(notes) > 0 {
			fmt.Fprintf(&noteBody, "%s:\n", id)
			for _, n := range notes {
				fmt.Fprintf(&noteBody, "- id: %s; created_at: %s; by: %s; kind: %s; text: %s\n", n.ID, n.CreatedAt, n.By, n.Kind, n.Text)
			}
		}
		raws = append(raws, strings.TrimSpace(string(raw)))
		citedRaws = append(citedRaws, raw)
		vendorLines[id] = vendorCommandLines(ImplementBody(string(raw)))
		if slices.Contains(cfg.LocalItems, id) {
			resumeLines[id] = resumeWordingLines(raw)
		}
		anchorLines[id] = anchorQuoteFindings(root, ImplementBody(string(raw)), sliceChecklistSections(string(raw))["Files"])
		absLines[id] = absPathCommandFindings(root, string(raw))
		renderLines[id] = renderTestFlagFindings(string(raw))
		changed, commits := filesChangedAfterSpec(ctx, d, root, id, raw)
		changedLines[id] = changed
		rewriteLines[id] = rewrittenStringFindings(ctx, d, root, removedPhrases(string(raw)), commits)
		c := specPathCandidates(string(raw))
		ask := append([]string{}, c...)
		seenAsk := map[string]bool{}
		for _, p := range c {
			seenAsk[p] = true
		}
		for _, p := range bareRefPaths(root, string(raw)) {
			if !implementNames(string(raw), p) {
				continue
			}
			if clean := filepath.Clean(p); clean == ".." || strings.HasPrefix(clean, "../") {
				continue
			}
			if !seenAsk[p] {
				seenAsk[p] = true
				ask = append(ask, p)
			}
		}
		slices.Sort(ask)
		ignored := gitIgnoredPaths(ctx, d, root, ask)
		ignoredLines[id] = ignoredPathFindings(root, c, ignored)
		driftLines[id] = fileAnchorDrift(ctx, d, root, root, id, sliceChecklistSections(string(raw))["Files"])
		newLines[id] = newFilesThatExist(root, string(raw))
		testLines[id] = failingTestsOutsideFiles(string(raw))
		baseLines[id] = baseSatisfiedFindings(root, string(raw))
		promptLines[id] = promptHelperFindings(root, string(raw))
		seqLines[id] = replySequenceFindings(root, string(raw))
		callLines[id] = callCountFindings(root, string(raw))
		hashLines[id] = pinnedHashTestFindings(root, string(raw))
		diffLines[id] = twoDotDiffFindings(string(raw))
		fakedLines[id] = fakedToolFindings(string(raw))
		fieldLines[id] = structFieldFindings(root, string(raw))
		wireLines[id] = wireMethodFindings(root, string(raw))
		stateLines[id] = stateDocFindings(root, string(raw))
		bareLines[id] = bareRefPathFindings(root, string(raw), ignored)
		ownGranted, err := roleCitedPaths([][]byte{raw}, root, d)
		if err != nil {
			return nil, err
		}
		bareLines[id] = append(bareLines[id], portedNameFindings(root, string(raw), ownGranted)...)
		helperLines[id] = portedHelperFindings(root, string(raw), ownGranted)
		fixtureLines[id] = cliFixtureFindings(root, string(raw))
		fixturePathLines[id] = cliFixturePathFindings(root, string(raw))
		renderBodyLines[id] = cliRenderBodyFindings(root, string(raw))
		deletedLines[id] = deletedSymbolFindings(root, string(raw))
		editedLines[id] = editedSymbolFindings(root, string(raw))
		editedConstLines[id] = editedConstValueFindings(root, string(raw))
		outsideTestLines[id] = outsideTestFindings(root, string(raw))
		addedRoleLines[id] = addedRoleFalseRowFindings(root, string(raw))
		suffixLines[id] = reportSuffixFindings(string(raw))
		changelogLines[id] = changelogOptOutFindings(changelogOn, string(raw))
		templateLines[id] = templateTestFindings(root, string(raw))
		renderFixtureLines[id] = renderFixtureTestFindings(root, string(raw))
		missing, err := missingCitedPaths(raw, root, worktreePath(cfg.Project, id), filepath.Dir(d.Store.Dir))
		if err != nil {
			return nil, err
		}
		missingLines[id] = missing
	}
	// The paths the items cite outside the checkout, one union for every row (adj 1240).
	granted, err := roleCitedPaths(citedRaws, root, d)
	if err != nil {
		return nil, err
	}
	tempDir := filepath.Join(cfg.Dir, "tmp")
	if err := os.MkdirAll(tempDir, 0o700); err != nil {
		return nil, fmt.Errorf("temp directory: %w", err)
	}
	reportPath := filepath.Join(cfg.Dir, "spec-check.md")
	before, err := specStatusAt(ctx, d, root, tracking)
	if err != nil {
		return nil, fmt.Errorf("read-only fingerprint: %w", err)
	}
	if before != baseline {
		return nil, errSpecStatusChanged
	}
	var text string
	exhausted := cfg.ledger.exhausted
	taskBase := strings.Join(cfg.Items, ", ") + " spec-check"
entries:
	for i, entry := range cfg.Lineup {
		if i < cfg.ledger.current || exhausted[entry.Vendor] {
			continue
		}
		if err := os.Remove(reportPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("old report: %w", err)
		}
		sections := []BriefSection{{Title: "Spec check", Body: "Check these slices in one pass: " + strings.Join(cfg.Items, ", ") + ". Report one `## Slice ID` section for each, in this order. The project checkout is your working directory; you may not change it. To find drifted anchors, run `slicer refs ID --root ROOT` for a slice you check, in exactly that form, with ROOT the project checkout; no other flag is allowed." + orientationRequest(cfg.LocalItems)}}
		if noteBody.Len() > 0 {
			sections = append(sections, BriefSection{Title: "Notes recorded after the spec", Body: noteBody.String()})
		}
		if s := vendorStepsSection(vendorLines); s != nil {
			sections = append(sections, *s)
		}
		if s := resumeWordingSection(resumeLines); s != nil {
			sections = append(sections, *s)
		}
		if s := citationAnchorsSection(anchorLines); s != nil {
			sections = append(sections, *s)
		}
		if s := absPathCommandsSection(absLines); s != nil {
			sections = append(sections, *s)
		}
		if s := renderTestFlagsSection(renderLines); s != nil {
			sections = append(sections, *s)
		}
		if s := filesChangedSection(changedLines); s != nil {
			sections = append(sections, *s)
		}
		if s := newOccurrencesSection(rewriteLines); s != nil {
			sections = append(sections, *s)
		}
		if s := ignoredPathsSection(ignoredLines); s != nil {
			sections = append(sections, *s)
		}
		if s := fileAnchorDriftSection(driftLines); s != nil {
			sections = append(sections, *s)
		}
		if s := newFilesExistSection(newLines); s != nil {
			sections = append(sections, *s)
		}
		if s := missingCitedSection(missingLines); s != nil {
			sections = append(sections, *s)
		}
		if s := baseSatisfiedSection(baseLines); s != nil {
			sections = append(sections, *s)
		}
		if s := failingTestsOutsideFilesSection(testLines); s != nil {
			sections = append(sections, *s)
		}
		if s := pinnedHashSection(hashLines); s != nil {
			sections = append(sections, *s)
		}
		if s := replySequenceSection(seqLines); s != nil {
			sections = append(sections, *s)
		}
		if s := callCountSection(callLines); s != nil {
			sections = append(sections, *s)
		}
		if s := promptHelperSection(promptLines); s != nil {
			sections = append(sections, *s)
		}
		if s := twoDotDiffSection(diffLines); s != nil {
			sections = append(sections, *s)
		}
		if s := fakedToolSection(fakedLines); s != nil {
			sections = append(sections, *s)
		}
		if s := structFieldSection(fieldLines); s != nil {
			sections = append(sections, *s)
		}
		if s := wireMethodSection(wireLines); s != nil {
			sections = append(sections, *s)
		}
		if s := stateDocSection(stateLines); s != nil {
			sections = append(sections, *s)
		}
		if s := bareRefPathSection(bareLines); s != nil {
			sections = append(sections, *s)
		}
		if s := cliFixtureSection(fixtureLines); s != nil {
			sections = append(sections, *s)
		}
		if s := cliFixturePathSection(fixturePathLines); s != nil {
			sections = append(sections, *s)
		}
		if s := cliRenderBodySection(renderBodyLines); s != nil {
			sections = append(sections, *s)
		}
		if s := deletedSymbolSection(deletedLines); s != nil {
			sections = append(sections, *s)
		}
		if s := portedHelperSection(helperLines); s != nil {
			sections = append(sections, *s)
		}
		if s := editedSymbolSection(editedLines); s != nil {
			sections = append(sections, *s)
		}
		if s := editedConstValueSection(editedConstLines); s != nil {
			sections = append(sections, *s)
		}
		if s := outsideTestSection(outsideTestLines); s != nil {
			sections = append(sections, *s)
		}
		if s := addedRoleFalseRowSection(addedRoleLines); s != nil {
			sections = append(sections, *s)
		}
		if s := reportSuffixSection(suffixLines); s != nil {
			sections = append(sections, *s)
		}
		if s := changelogOptOutSection(changelogLines); s != nil {
			sections = append(sections, *s)
		}
		if s := templateTestSection(templateLines); s != nil {
			sections = append(sections, *s)
		}
		if s := renderFixtureTestSection(renderFixtureLines); s != nil {
			sections = append(sections, *s)
		}
		sliceJSON := "[" + strings.Join(raws, ",") + "]"
		if cfg.Project.Adj {
			w := runrec.Writer{Now: d.Now, Sleep: d.Sleep, Backoff: d.Backoff}
			check := SkipUnknownAreas(ctx, d.Adj, root, SkipConfigKeys(ctx, d.Slicer, root, SkipCodeNames(root, func(key string) (string, *adjcli.Record, error) {
				return d.Adj.CheckRecord(ctx, w, root, key)
			})))
			show := func(id int) (*adjcli.Record, error) {
				return d.Adj.Show(ctx, root, id)
			}
			if s := SpecCitedDecisions([]byte(sliceJSON), check, show, NewSpecDependencyReads(ctx, d.Adj, d.Slicer, root)); s != nil {
				sections = append(sections, *s)
			}
		} else {
			sections = append(sections, BriefSection{Title: "No decision log", Body: noAdjBody})
		}
		if cmd := cfg.Project.HelpCommand; cmd != "" {
			sections = append(sections, BriefSection{Title: "Project CLI help", Body: "You may run `" + cmd + " --help` and `" + cmd + " SUBCOMMAND --help` from the project root, with `--help` as the last word, to confirm a flag the slice cites."})
		}
		cited, copies, err := roleCitedGrant(entry.Vendor, granted, tempDir)
		if err != nil {
			return nil, err
		}
		brief, err := BuildBrief(BriefInput{
			Allow: implementerPerm.Allow,
			Role:  RoleSpecCheck, Vendor: entry.Vendor, ReadOnly: true, SliceID: strings.Join(cfg.Items, ", "), Worktree: root, TempDir: tempDir, TMPDir: tempDir, ReportPath: reportPath,
			SliceJSON: sliceJSON, EnvLines: cfg.Project.EnvironmentLines,
			Sections:   sections,
			CitedPaths: cited, CitedCopies: copies, CheckPaths: granted,
		})
		if err != nil {
			return nil, err
		}
		req := Request{
			SpecProject: cfg.Project.Name, SpecItems: append([]string(nil), cfg.Items...), ProjectRoot: cfg.Project.Path,
			Role: RoleSpecCheck, Round: 1, Vendor: entry.Vendor, Model: entry.Model, Effort: entry.Effort,
			Brief: brief, Worktree: root, TempDir: tempDir, TMPDir: tempDir, ReportPath: reportPath,
			Allowlist: perm.Allow, ReadOnly: perm.ReadOnly,
			HelpCommand: cfg.Project.HelpCommand, CitedPaths: cited,
		}
		task := taskBase

		// A round that ends with denied commands and no valid report, or a
		// malformed report, is resumed once in its own session (S266,
		// *proposed* (S2174)); a valid report on an ok exit is kept despite
		// denials. Every other outcome leaves this loop.
		for {
			stepID := ""
			if cfg.ledger != nil && cfg.ledger.run != "" {
				step, err := d.Slicer.RelayStep(ctx, cfg.ledger.writer, root, cfg.ledger.run, slicercli.StepSpec{Role: cfg.ledger.contract.LedgerRole(RoleSpecCheck), Agent: entry.Vendor, Vendor: entry.Vendor, Model: entry.Model, Reasoning: entry.Effort, Phase: "start", Task: task})
				if err == nil {
					stepID = step.ID
				}
			}
			res, runErr := d.runSpecRole(ctx, req)

			class := res.Exit
			if runErr != nil || class == "" {
				class = ExitError
			}
			// The nudge, when this round earned one: the same session, the
			// same row, the error and the expected forms. Only an untouched
			// tree and a still HEAD qualify, so the checks below keep their
			// order of precedence for a role that changed something.
			var problem error
			var nudge string
			switch {
			case len(res.Denials) > 0 && (class != ExitOK || func() bool {
				_, perr := ParseSpecCheck(readSpecReport(reportPath, res.Report), cfg.Items)
				return perr != nil
			}()):
				problem = &specDenialError{text: denialTexts(res.Denials)}
				nudge = specDenialNudge(res.Denials, cfg.Items)
			case class == ExitOK:
				if _, perr := ParseSpecCheck(readSpecReport(reportPath, res.Report), cfg.Items); perr != nil {
					problem = perr
					nudge = specShapeNudge(perr, cfg.Items)
				}
			}
			if stepID != "" {
				phase := "done"
				reason := ""
				if problem != nil && runErr == nil && res.Exit == ExitOK {
					// The round ran to its end but its answer is refused: the
					// run tree should explain the second spec-check row.
					phase, reason = "fail", specProblemReason(res.Denials)
				}
				if runErr != nil || res.Exit != ExitOK {
					phase = "fail"
					reason = res.Reason
					if reason == "" && problem != nil {
						reason = specProblemReason(res.Denials)
					}
					if reason == "" {
						reason = string(res.Exit)
					}
					if runErr != nil {
						reason = runErr.Error()
						// A cancel with a cause, such as the ork command that
						// asked for the check exiting, names it (S1261).
						if cause := context.Cause(ctx); ctx.Err() != nil && !errors.Is(cause, context.Canceled) && !errors.Is(cause, context.DeadlineExceeded) {
							reason = cause.Error()
						}
					}
				}
				d.Slicer.RelayStep(context.WithoutCancel(ctx), cfg.ledger.writer, root, cfg.ledger.run, slicercli.StepSpec{Step: stepID, Phase: phase, Reason: strings.Join(strings.Fields(reason), " ")})
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			after, statusErr := specStatusAt(ctx, d, root, tracking)
			if statusErr != nil {
				return nil, fmt.Errorf("read-only fingerprint: %w", statusErr)
			}
			afterHead, err := specHeadAt(ctx, d, root)
			if err != nil {
				return nil, err
			}
			// A move whose commits touch only the project's tracking files, with
			// every checked spec unchanged, is not main moving (S933, adj 901):
			// the resume guard and the HEAD check below, and any later round,
			// compare against the new HEAD.
			if afterHead != head && specHeadMoveIgnored(ctx, d, root, tracking, head, afterHead, cfg.Items, specFPs) {
				head = afterHead
			}
			resumable := class == ExitOK || class == ExitError
			if problem != nil && resumable && !cfg.ledger.resumed && res.Session != "" && afterHead == head && after == before {
				cfg.ledger.resumed, cfg.ledger.first = true, problem
				if err := os.Remove(reportPath); err != nil && !errors.Is(err, os.ErrNotExist) {
					return nil, fmt.Errorf("old report: %w", err)
				}
				req.Resume, req.Brief, task = res.Session, nudge+orientationRequest(cfg.LocalItems), taskBase+" resumed with error"
				continue
			}
			if problem != nil && len(res.Denials) > 0 {
				return nil, problem
			}
			if afterHead != head {
				return nil, errSpecMainMoved
			}
			if after != before {
				return nil, treeChangedError(errSpecTreeChanged, before, after)
			}
			if class == ExitOK {
				text = readSpecReport(reportPath, res.Report)
				if len(res.Denials) > 0 {
					fmt.Fprintf(os.Stderr, "ork: spec-check %s finished with denied commands: %s\n", strings.Join(cfg.Items, ", "), denialTexts(res.Denials))
				}
				break entries
			}
			if class == ExitOutOfCredits {
				exhausted[entry.Vendor] = true
			}
			// A rate limit or out of credits marks the vendor out for the rounds
			// of every run too, as a role round does (S379, *proposed*).
			if class == ExitRateLimited || class == ExitOutOfCredits {
				reason := strings.TrimSpace(res.Reason)
				if reason == "" {
					reason = string(class)
				}
				d.Vendors.MarkOut(entry.Vendor, reason, d.now())
			}
			// The next row is the first whose vendor is not out. When every row
			// left is on a vendor that is out, the first of them that is not
			// exhausted is tried anyway, as skipVendorsOut does.
			next := i + 1
			for next < len(cfg.Lineup) && (exhausted[cfg.Lineup[next].Vendor] || d.Vendors.IsOut(cfg.Lineup[next].Vendor)) {
				next++
			}
			if next >= len(cfg.Lineup) {
				next = i + 1
				for next < len(cfg.Lineup) && exhausted[cfg.Lineup[next].Vendor] {
					next++
				}
			}
			if fallbackExit(class) && next < len(cfg.Lineup) {
				cfg.ledger.current = next
				continue entries
			}
			msg := fmt.Sprintf("spec-check (%s %s %s) exited %s", entry.Vendor, entry.Model, entry.Effort, class)
			return nil, errors.New(withExitCause(msg, class, res.Reason, runErr))
		}
	}
	verdicts, err := ParseSpecCheck(text, cfg.Items)
	if err != nil {
		return nil, keepFailedSpecReport(cfg, text, err)
	}
	if err := os.WriteFile(reportPath, []byte(text), 0600); err != nil {
		return nil, fmt.Errorf("save spec report: %w", err)
	}
	removeFailedSpecReports(cfg.Dir) // a passing check keeps none, even from its own first attempt (S494)
	clean, feedback := splitToolFeedback(RoleSpecCheck, text)
	// A spec check has no run record, so its tool feedback is staged and not
	// kept (S389, *proposed*; adj 417; S2098). The entry's key keeps a retried
	// check from staging twice; a failure changes no verdict.
	if len(feedback) > 0 {
		item := ""
		if len(cfg.Items) == 1 {
			item = cfg.Items[0]
		}
		StageToolFeedback(ctx, d, cfg.Project, item, ToolFeedbackSource{SpecItems: cfg.Items}, feedback)
	}
	owner, _ := section(clean, ownerHeading)
	packs := map[string]string{}
	for _, id := range cfg.LocalItems {
		for _, line := range strings.Split(clean, "\n") {
			heading := strings.TrimSpace(line)
			item, ok := strings.CutPrefix(heading, "## Orientation ")
			if !ok || !strings.EqualFold(item, id) {
				continue
			}
			if body, ok := section(clean, strings.TrimSuffix(line, "\r")); ok {
				if pack := limitOrientation(body); pack != "" {
					packs[id] = pack
				}
			}
			break
		}
	}
	return &SpecCheckResult{Verdicts: verdicts, Specs: specs, OwnerNeeded: SpecOwnerText(owner), Orientations: packs}, nil
}

func orientationRequest(ids []string) string {
	var b strings.Builder
	for _, id := range ids {
		fmt.Fprintf(&b, "\nWrite `## Orientation %s` after `## Owner needed`: this slice's planned implementer is local. Follow the orientation format in your role prompt. Keep the whole pack within 300 lines and 12,000 characters.", id)
	}
	return b.String()
}

// limitOrientation counts Unicode characters and includes the truncation notice
// in both limits. The saved pack and the brief use the same bounded text.
func limitOrientation(body string) string {
	body = strings.TrimSpace(body)
	lines := strings.Split(body, "\n")
	if len(lines) <= 300 && len([]rune(body)) <= 12000 {
		return body
	}
	const notice = "\n[Orientation truncated.]"
	if len(lines) > 299 {
		body = strings.Join(lines[:299], "\n")
	}
	runes := []rune(body)
	if len(runes) > 12000-len(notice) {
		body = string(runes[:12000-len(notice)])
	}
	return strings.TrimRight(body, "\n") + notice
}

// SpecOwnerText is the Owner needed text of a spec check that ork shows (S264,
// *proposed*): the body of the section without its code fence lines, trimmed.
// It is empty when the first non-blank line says none, so prose the role
// writes after a none does not reach the screen. The saved report keeps it all.
func SpecOwnerText(body string) string {
	var kept []string
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			continue
		}
		kept = append(kept, line)
	}
	text := strings.TrimSpace(strings.Join(kept, "\n"))
	first, _, _ := strings.Cut(text, "\n")
	if isNone(first) {
		return ""
	}
	return text
}

// runSpecRole applies the shared pool and elapsed limit to a local spec
// check, which has no Engine run. Cancellation is joined before the slot is
// released. A cloud spec check runs under the hung-role watchdog (S934): a
// round silent for the hung limit is ended as an error exit, so the next
// lineup row runs the check and no vendor is marked out.
func (d Deps) runSpecRole(ctx context.Context, req Request) (Result, error) {
	// A spec check role never waits at the rebuild hold, so it never keeps the
	// spec lock behind a drain (S1365; adj 997).
	if !IsLocalVendor(req.Vendor) {
		return d.runCloudSpecRole(ctx, req)
	}
	release, _, err := d.Vendors.Acquire(ctx, req.Vendor)
	if err != nil {
		return Result{}, err
	}
	defer release()
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	e := Engine{d: d}
	watch, stop, expired := e.watchRole(runCtx, cancel, req.Vendor)
	defer stop()
	req.OnEvent = watch.touch
	req.OnLive = func(Live) { watch.touch() }
	res, runErr := d.Runner.Run(runCtx, req)
	stop()
	if ctx.Err() == nil && expired() && runErr != nil {
		res.Reason = "local role exceeded " + formatLimit(LocalRoleAfter)
		runErr = fmt.Errorf("%s: %w", res.Reason, runErr)
	}
	return res, runErr
}

// runCloudSpecRole runs a cloud spec check under the watchdog. The event hooks
// a caller set still run. A runner without an error finished by itself; its
// result stands even when it returned in the tick the watchdog fired.
func (d Deps) runCloudSpecRole(ctx context.Context, req Request) (Result, error) {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	e := Engine{d: d}
	watch, stop, expired := e.watchRole(runCtx, cancel, req.Vendor)
	defer stop()
	onEvent, onLive := req.OnEvent, req.OnLive
	req.OnEvent = func() {
		watch.touch()
		if onEvent != nil {
			onEvent()
		}
	}
	req.OnLive = func(l Live) {
		watch.touch()
		if onLive != nil {
			onLive(l)
		}
	}
	res, runErr := d.Runner.Run(runCtx, req)
	stop()
	if ctx.Err() == nil && expired() && runErr != nil {
		limit, _ := d.hungLimit()
		res.Exit = ExitError
		res.Reason = "spec-check hung: no output for " + formatLimit(limit)
		runErr = fmt.Errorf("%s: %w", res.Reason, runErr)
	}
	return res, runErr
}

// specProblemReason is the short ledger reason of a refused spec check round.
func specProblemReason(denials []runrec.DeniedCommand) string {
	if len(denials) == 0 {
		return "report shape"
	}
	reason := "denied: " + denialTexts(denials)
	if r := []rune(reason); len(r) > 80 {
		reason = string(r[:77]) + "..."
	}
	return reason
}

// specShapeNudge is the prompt of a spec check session resumed after a
// malformed report: the shape problems and the forms the report may take.
func specShapeNudge(err error, ids []string) string {
	return "ork checked your report and refused it: " + err.Error() + "\n\n" +
		"Write the whole report again as your final message, as plain text with no code fence. " +
		"It has one `## Slice ID` section for each of " + strings.Join(ids, ", ") + ", in that order. " +
		"Under each, write `Ready` alone or followed by `Finding: TEXT` lines (a correction that is not an owner question), or one or more question blocks that each start with `Question:` " +
		"(then `Options:` with lines `1. label: summary`, `Recommend: N - reason`, and an optional `Decision key:` line). " +
		"`Finding:` lines may come before, between or after the question blocks. " +
		"End with the shared `## Owner needed` section (`none` when nothing is open). " +
		"You may only read the tree. Do not start the check over; fix the report from what you already read.\n"
}

// specDenialNudge is the prompt of a spec check session resumed after denied
// commands: what was denied, how to read without it, and the report forms.
func specDenialNudge(denials []runrec.DeniedCommand, ids []string) string {
	var b strings.Builder
	b.WriteString("These commands were denied and did not run:\n\n")
	const shown = 10
	for i, d := range denials {
		if i == shown {
			fmt.Fprintf(&b, "- and %d more\n", len(denials)-shown)
			break
		}
		b.WriteString("- " + d.Text() + "\n")
	}
	b.WriteString("\nYou may only read the tree. Use one command per call: no pipe, no `&&`, no `;`, no redirect, no subshell. " +
		"Do not repeat a denied command; use the built-in read, search and list tools, or a plainer single command. " +
		"Read what you still need, then give the whole report as your final message, as plain text with no code fence: " +
		"one `## Slice ID` section for each of " + strings.Join(ids, ", ") + ", in that order, holding `Ready` (optionally followed by `Finding:` lines) or question blocks that start with `Question:`. " +
		"`Finding:` lines may come before, between or after the question blocks. " +
		"Then the shared `## Owner needed` section.\n")
	return b.String()
}

// readSpecReport returns the report file's text, else the vendor's final
// result text (role.report-io).
func readSpecReport(path, fallback string) string {
	if b, err := clirun.ReadRegularFile(path); err == nil && strings.TrimSpace(string(b)) != "" {
		return string(b)
	}
	return fallback
}

var sliceHeading = regexp.MustCompile(`^## Slice (\S+)\s*$`)

// findingLine reads one `Finding:` line of a spec check section, after an
// optional list marker. A line with nothing after the colon is not a finding.
func findingLine(line string) (string, bool) {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(strings.TrimPrefix(line, "- "), "* ")
	finding, ok := strings.CutPrefix(line, "Finding:")
	finding = strings.TrimSpace(finding)
	return finding, ok && finding != ""
}

// startsWithQuestion reports whether the first line of a spec check section
// that is neither blank nor a `Finding:` line starts with `Question:`.
func startsWithQuestion(lines []string) bool {
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if _, ok := findingLine(line); ok {
			continue
		}
		return strings.HasPrefix(strings.TrimSpace(line), "Question:")
	}
	return false
}

// ParseSpecCheck reads a spec check report: one `## Slice ID` section for
// each id, holding `Ready` or question blocks. The findings of a slice with
// question blocks may come before, between or after them. The `Ready` case
// takes `Finding:` lines after `Ready`. The shared `## Owner needed` section
// follows. The verdicts come back in the order of ids. Every way the report
// breaks the shape is listed in the *ShapeError.
func ParseSpecCheck(text string, ids []string) ([]SpecVerdict, error) {
	text, _ = splitToolFeedback("", text) // advisory, no part of a verdict (relay v12)
	var problems []string
	type part struct {
		id    string
		lines []string
	}
	var parts []*part
	var cur *part
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if m := sliceHeading.FindStringSubmatch(line); m != nil {
			cur = nil
			id := m[1]
			// The role may change an id's case (S374 for s374); the batch
			// id is the one that counts.
			if i := slices.IndexFunc(ids, func(b string) bool { return strings.EqualFold(b, id) }); i >= 0 {
				id = ids[i]
			}
			switch {
			case !slices.Contains(ids, id):
				problems = append(problems, fmt.Sprintf("a section for %s, which is not in the batch", id))
			case slices.ContainsFunc(parts, func(p *part) bool { return p.id == id }):
				problems = append(problems, fmt.Sprintf("two sections for %s", id))
			default:
				cur = &part{id: id}
				parts = append(parts, cur)
			}
			continue
		}
		if strings.HasPrefix(line, "## ") {
			cur = nil
			continue
		}
		if cur != nil {
			cur.lines = append(cur.lines, line)
		}
	}
	if _, ok := section(text, ownerHeading); !ok {
		problems = append(problems, fmt.Sprintf("no %q section", ownerHeading))
	}
	var verdicts []SpecVerdict
	for _, id := range ids {
		i := slices.IndexFunc(parts, func(p *part) bool { return p.id == id })
		if i < 0 {
			problems = append(problems, fmt.Sprintf("no section for %s", id))
			continue
		}
		body := strings.TrimSpace(strings.Join(parts[i].lines, "\n"))
		lines := strings.Split(body, "\n")
		first := strings.TrimSuffix(strings.TrimSpace(lines[0]), ".")
		switch {
		case strings.EqualFold(first, "ready"):
			var findings []string
			invalid := false
			for _, line := range lines[1:] {
				if strings.TrimSpace(line) == "" {
					continue
				}
				finding, ok := findingLine(line)
				if !ok {
					invalid = true
					break
				}
				findings = append(findings, finding)
			}
			if invalid {
				problems = append(problems, fmt.Sprintf("%s: write Ready, then only lines that start with Finding:", id))
				continue
			}
			verdicts = append(verdicts, SpecVerdict{Item: id, Ready: true, Findings: findings})
		case startsWithQuestion(lines):
			// Findings are no part of a question, so they are not filed with it.
			var findings, rest []string
			for _, line := range lines {
				if finding, ok := findingLine(line); ok {
					findings = append(findings, finding)
					continue
				}
				rest = append(rest, line)
			}
			qs, err := ParseOwnerQuestions(strings.Join(rest, "\n"))
			if err != nil {
				problems = append(problems, fmt.Sprintf("%s: %v", id, err))
				continue
			}
			verdicts = append(verdicts, SpecVerdict{Item: id, Questions: qs, Findings: findings})
		default:
			problems = append(problems, fmt.Sprintf("%s: write Ready, or question blocks that start with Question:", id))
		}
	}
	if len(problems) > 0 {
		return nil, &ShapeError{Problems: problems}
	}
	return verdicts, nil
}

// SpecAnswerConfig is the owner's answers to one slice's spec questions.
type SpecAnswerConfig struct {
	ReusedIDs []int // adj records reused read-only, parallel to Questions
	Project   registry.Project
	Item      string
	Questions []SpecQuestion
	Answers   []string // one for each question: an option as "Label: summary", or free text
	Adj       bool     // file the keyed questions in adj
	By        string   // the owner's name for adj, from ResolveOwner
}

// FiledAnswer is one answered question as FileSpecAnswers returns it: the
// question's title and decision key, the answer as recorded and the adj record
// that holds it (0 when nothing was filed).
type FiledAnswer struct {
	Title  string `json:"title"`
	Key    string `json:"key,omitempty"`
	Answer string `json:"answer"`
	ID     int    `json:"id,omitempty"`
	// Already is set when adj already decided the key, so nothing was filed (S2227).
	Already bool `json:"already,omitempty"`
}

// ErrEmptyAnswer is the error of ResolveSpecAnswer for an answer with no text.
var ErrEmptyAnswer = errors.New("empty answer")

// AnswerRangeError is the error of ResolveSpecAnswer for a number that names
// no option; Max is the number of options.
type AnswerRangeError struct{ Max int }

func (e *AnswerRangeError) Error() string {
	return fmt.Sprintf("answer must be 1-%d or text", e.Max)
}

// ResolveSpecAnswer turns an owner's value for a question into the answer that
// is recorded. Whitespace is collapsed. For a question with options, a number
// picks that option, and the text of an option's label, in any case, picks it
// too; both give "Label: summary" (S404). Any other text is a free answer, and
// so is every value for a question with no options. An empty value is
// ErrEmptyAnswer, and a number out of range is an *AnswerRangeError.
func ResolveSpecAnswer(q SpecQuestion, value string) (string, error) {
	value = strings.Join(strings.Fields(value), " ")
	if value == "" {
		return "", ErrEmptyAnswer
	}
	if q.Ask == nil {
		return value, nil
	}
	options := q.Ask.Options
	if n, err := strconv.Atoi(value); err == nil || errors.Is(err, strconv.ErrRange) {
		if err != nil || n < 1 || n > len(options) {
			return "", &AnswerRangeError{Max: len(options)}
		}
		return strings.Join(strings.Fields(options[n-1].Label+": "+options[n-1].Summary), " "), nil
	}
	// S404: the text of an option's label picks that option.
	for _, o := range options {
		if strings.EqualFold(strings.TrimSpace(o.Label), value) {
			return strings.Join(strings.Fields(o.Label+": "+o.Summary), " "), nil
		}
	}
	return value, nil
}

// RecordSpecAnswers writes the answers into the slice's spec as one
// "Owner decisions (date):" paragraph appended to its Implement section: the
// header on the first line, then one "title -> answer [key]." line for each
// question, so a check can tell a title from the answer (adj 569). It then
// files each answered question that has a decision key in adj through the
// answer path of a run (S28). It returns the paragraph, which the run of the
// item carries into its briefs (a worktree does not see the main checkout's
// edit until it lands), and notices that say what went to adj, or why not.
func RecordSpecAnswers(ctx context.Context, d Deps, cfg SpecAnswerConfig) (string, []string, error) {
	if len(cfg.Questions) == 0 || len(cfg.Answers) != len(cfg.Questions) {
		return "", nil, fmt.Errorf("%s needs one answer for each of its %d questions", cfg.Item, len(cfg.Questions))
	}
	answers := make([]string, len(cfg.Answers))
	for i, a := range cfg.Answers {
		if answers[i] = strings.Join(strings.Fields(a), " "); answers[i] == "" {
			return "", nil, fmt.Errorf("answer %d of %s is empty", i+1, cfg.Item)
		}
	}
	date := d.now().Format("2006-01-02")
	var para strings.Builder
	fmt.Fprintf(&para, "Owner decisions (%s):", date)
	for i, q := range cfg.Questions {
		title := ""
		if q.Ask != nil {
			title = q.Ask.Title
		}
		fmt.Fprintf(&para, "\n%s -> %s", title, answers[i])
		if q.Key != "" {
			if i < len(cfg.ReusedIDs) && cfg.ReusedIDs[i] > 0 {
				fmt.Fprintf(&para, " [%s, adj %d]", q.Key, cfg.ReusedIDs[i])
			} else {
				fmt.Fprintf(&para, " [%s]", q.Key)
			}
		}
		para.WriteString(".")
	}
	root := cfg.Project.Path
	wr := runrec.Writer{Now: d.now, Sleep: d.Sleep, Backoff: d.Backoff}
	if err := d.Slicer.EditAppend(ctx, wr, root, cfg.Item, "Implement", para.String()); err != nil {
		return "", nil, err
	}
	_, notices := FileSpecAnswers(ctx, d, cfg)
	return para.String(), notices, nil
}

// FileSpecAnswers files each answered question that has a decision key in adj
// through the answer path of a run (S28), when cfg.Adj is set, and writes
// nothing to the spec. It returns one FiledAnswer for each answered question,
// in order, with the adj record's ID when the answer was filed or the key was
// already decided (0 when nothing is in adj), and notices that say what went
// to adj, or why not. Answers are parallel to Questions; whitespace in them
// is collapsed, as RecordSpecAnswers records them.
func FileSpecAnswers(ctx context.Context, d Deps, cfg SpecAnswerConfig) ([]FiledAnswer, []string) {
	var out []FiledAnswer
	for i, q := range cfg.Questions {
		if i >= len(cfg.Answers) {
			break
		}
		title := ""
		if q.Ask != nil {
			title = q.Ask.Title
		}
		out = append(out, FiledAnswer{Title: title, Key: q.Key, Answer: strings.Join(strings.Fields(cfg.Answers[i]), " ")})
	}
	if !cfg.Adj {
		return out, nil
	}
	var notices []string
	if strings.TrimSpace(cfg.By) == "" {
		// One notice for the whole item, not one for each key (S314).
		var keys []string
		for _, a := range out {
			if a.Key != "" {
				keys = append(keys, a.Key)
			}
		}
		if len(keys) > 0 {
			notices = append(notices, "no owner set; run ork settings set --owner NAME (not filed in adj: "+strings.Join(keys, ", ")+")")
		}
		return out, notices
	}
	wr := runrec.Writer{Now: d.now, Sleep: d.Sleep, Backoff: d.Backoff}
	date := d.now().Format("2006-01-02")
	for i, a := range out {
		if a.Key == "" {
			continue
		}
		q := cfg.Questions[i]
		// Adj's rule: only an option the owner picked is an option decision.
		// Free text is recorded in the slice and not filed.
		if !pickedOption(q, a.Answer) {
			notices = append(notices, "not filed in adj: "+a.Key+" (free text answer, not one of the options)")
			continue
		}
		// The why names the date and the slice the question came from (the
		// answer comes before any run of it).
		why := "Answered in ork on " + date + ": " + a.Title + " (" + cfg.Item + ")"
		id, already, err := decideInAdj(ctx, d, wr, cfg.Project.Path, a.Key, a.Title, cfg.Item, q.Text, a.Answer, why, cfg.By)
		switch {
		case err != nil:
			notices = append(notices, "not filed in adj: "+a.Key+": "+err.Error())
		case already:
			out[i].ID = id
			out[i].Already = true
			notices = append(notices, fmt.Sprintf("already decided in adj: %s (adj %d); not changed", a.Key, id))
		default:
			out[i].ID = id
			notices = append(notices, fmt.Sprintf("filed in adj: %s (adj %d)", a.Key, id))
		}
	}
	return out, notices
}

// SpecReuse is the unresolved part of a verdict after exact-key adj lookup.
// Waiting retains the original blocks so the daemon can recheck open records
// without rerunning the role. Reused answers never file a new adj record.
type SpecReuse struct {
	Questions, Waiting []SpecQuestion
	WaitsOn            []int
	Notices            []string
	Decisions          string
}

// ReuseSpecAnswers resolves keyed questions through adj and records fitting
// answers in the slice. Missing or failed lookups leave the question open.
func ReuseSpecAnswers(ctx context.Context, d Deps, project registry.Project, item string, questions []SpecQuestion) (SpecReuse, error) {
	var out SpecReuse
	var reused []SpecQuestion
	var answers []string
	var ids []int
	w := runrec.Writer{Now: d.now, Sleep: d.Sleep, Backoff: d.Backoff}
	for _, q := range questions {
		q.Previous = ""
		if !project.Adj || q.Key == "" {
			out.Questions = append(out.Questions, q)
			continue
		}
		state, record, err := d.Adj.CheckRecord(ctx, w, project.Path, q.Key)
		if err != nil {
			out.Notices = append(out.Notices, "adj check "+q.Key+": "+strings.Join(strings.Fields(err.Error()), " "))
			out.Questions = append(out.Questions, q)
			continue
		}
		switch state {
		case "open":
			out.Waiting = append(out.Waiting, q)
			if !slices.Contains(out.WaitsOn, record.ID) {
				out.WaitsOn = append(out.WaitsOn, record.ID)
			}
			continue
		case "decided":
			answer := record.Decision
			for _, option := range record.Options {
				if option.Label == answer {
					answer = option.Label + ": " + option.Summary
					break
				}
			}
			answer = strings.Join(strings.Fields(answer), " ")
			if pickedOption(q, answer) {
				reused = append(reused, q)
				answers = append(answers, answer)
				ids = append(ids, record.ID)
				continue
			}
			q.Previous = "decided as " + answer + " on " + record.DecidedAt
		}
		out.Questions = append(out.Questions, q)
	}
	if len(reused) > 0 {
		var err error
		out.Decisions, _, err = RecordSpecAnswers(ctx, d, SpecAnswerConfig{Project: project, Item: item, Questions: reused, Answers: answers, ReusedIDs: ids})
		if err != nil {
			return SpecReuse{}, err
		}
	}
	return out, nil
}

// pickedOption reports whether the answer is one of the question's options as
// the clients write it: "Label: summary".
func pickedOption(q SpecQuestion, answer string) bool {
	if q.Ask == nil {
		return false
	}
	for _, o := range q.Ask.Options {
		if answer == strings.Join(strings.Fields(o.Label+": "+o.Summary), " ") {
			return true
		}
	}
	return false
}
