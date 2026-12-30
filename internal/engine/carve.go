// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// The carve (S359, *proposed*; adj 337, 338): when a slice above size S is
// run on a local implementer, the spec check row reads the slice once, read
// only, and proposes slivers. ork files each one under the slice with
// `slicer add --parent` and the run is the chain of those slivers (S62). The
// role is the spec check's (its row, its read-only permission, its fingerprint)
// with the carve prompt (roles.CarvePrompt) as its task; it writes no file but
// its report.

// CarvedSliver is one sliver the carve role proposes: what slicer needs to file
// it and what its implementer needs to start.
type CarvedSliver struct {
	Title  string
	Effort int // 1 or 2; a report with no Effort line is 1 (S1544)
	Files  []string
	Tests  []string
	Checks []string
}

// CarveConfig describes one carve: the slice, the spec check row's chain and a
// directory that holds the role's temp directory and its report.
type CarveConfig struct {
	Project registry.Project
	Item    string
	Lineup  []runrec.LineupEntry // the spec check row, then its fallbacks
	Dir     string               // the caller owns it
	// Findings are the spec check's findings on the item, which the carve brief
	// names so that the slivers cover them (S2187).
	Findings []string
}

var errCarveStatusChanged = errors.New("the main checkout changed during the carve")

// RunCarve runs the carve pass over cfg.Item and returns the slivers the role
// proposes. It runs read-only: a change in the project checkout, or a moving
// HEAD, refuses the carve. It writes nothing to slicer, and a carve that fails
// leaves nothing behind, so running it again is safe.
func RunCarve(ctx context.Context, d Deps, cfg CarveConfig) ([]CarvedSliver, error) {
	if len(cfg.Lineup) == 0 {
		return nil, errors.New("the lineup has no spec-check row")
	}
	if d.Runner == nil {
		return nil, errors.New("carve needs a runner")
	}
	perm, err := ResolvePermission(cfg.Project, RoleSpecCheck)
	if err != nil {
		return nil, err
	}
	implementerPerm, err := ResolvePermission(cfg.Project, RoleImplementer)
	if err != nil {
		return nil, err
	}
	root := cfg.Project.Path
	head, err := specHeadAt(ctx, d, root)
	if err != nil {
		return nil, err
	}
	before, err := gitStatusAt(ctx, d, root)
	if err != nil {
		return nil, fmt.Errorf("read-only fingerprint: %w", err)
	}
	raw, err := d.Slicer.ShowRaw(ctx, root, cfg.Item)
	if err != nil {
		return nil, fmt.Errorf("slicer show %s: %w", cfg.Item, err)
	}
	if _, err := SpecFingerprint(raw); err != nil {
		return nil, fmt.Errorf("%s: %w", cfg.Item, err)
	}
	granted, err := roleCitedPaths([][]byte{raw}, root, d)
	if err != nil {
		return nil, err
	}
	tempDir := filepath.Join(cfg.Dir, "tmp")
	if err := os.MkdirAll(tempDir, 0o700); err != nil {
		return nil, fmt.Errorf("temp directory: %w", err)
	}
	reportPath := filepath.Join(cfg.Dir, "carve.md")
	exhausted := map[string]bool{}
	var text string
entries:
	for i, entry := range cfg.Lineup {
		if exhausted[entry.Vendor] {
			continue
		}
		if err := os.Remove(reportPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("old report: %w", err)
		}
		cited, copies, err := roleCitedGrant(entry.Vendor, granted, tempDir)
		if err != nil {
			return nil, err
		}
		brief, err := BuildBrief(BriefInput{
			Allow: implementerPerm.Allow,
			Role:  RoleSpecCheck, Vendor: entry.Vendor, ReadOnly: true, SliceID: cfg.Item, Worktree: root, TempDir: tempDir, ReportPath: reportPath,
			SliceJSON: "[" + strings.TrimSpace(string(raw)) + "]", EnvLines: cfg.Project.EnvironmentLines,
			Carve: true, Findings: cfg.Findings,
			CitedPaths: cited, CitedCopies: copies,
		})
		if err != nil {
			return nil, err
		}
		res, runErr := d.runSpecRole(ctx, Request{
			SpecProject: cfg.Project.Name, SpecItems: []string{cfg.Item}, ProjectRoot: root,
			Role: RoleSpecCheck, Round: 1, Vendor: entry.Vendor, Model: entry.Model, Effort: entry.Effort,
			Brief: brief, Worktree: root, TempDir: tempDir, ReportPath: reportPath,
			Allowlist: perm.Allow, ReadOnly: perm.ReadOnly, CitedPaths: cited,
		})
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		after, err := gitStatusAt(ctx, d, root)
		if err != nil {
			return nil, fmt.Errorf("read-only fingerprint: %w", err)
		}
		afterHead, err := specHeadAt(ctx, d, root)
		if err != nil {
			return nil, err
		}
		class := res.Exit
		if runErr != nil || class == "" {
			class = ExitError
		}
		switch {
		case afterHead != head:
			return nil, errSpecMainMoved
		case after != before:
			return nil, treeChangedError(errCarveStatusChanged, before, after)
		case len(res.Denials) > 0 && (class != ExitOK || func() bool { _, err := ParseCarve(readSpecReport(reportPath, res.Report)); return err != nil }()):
			return nil, &specDenialError{text: denialTexts(res.Denials)}
		}
		if class == ExitOK {
			text = readSpecReport(reportPath, res.Report)
			if len(res.Denials) > 0 {
				fmt.Fprintf(os.Stderr, "ork: carve %s finished with denied commands: %s\n", cfg.Item, denialTexts(res.Denials))
			}
			break entries
		}
		if class == ExitOutOfCredits {
			exhausted[entry.Vendor] = true
		}
		next := i + 1
		for next < len(cfg.Lineup) && exhausted[cfg.Lineup[next].Vendor] {
			next++
		}
		if fallbackExit(class) && next < len(cfg.Lineup) {
			continue entries
		}
		msg := fmt.Sprintf("carve (%s %s %s) exited %s", entry.Vendor, entry.Model, entry.Effort, class)
		return nil, errors.New(withExitCause(msg, class, res.Reason, runErr))
	}
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("carve: the role gave no report")
	}
	if err := os.WriteFile(reportPath, []byte(text), 0o600); err != nil {
		return nil, fmt.Errorf("save carve report: %w", err)
	}
	return ParseCarve(text)
}

// carveLabel is the line that opens one of a sliver's lists.
var carveLabel = regexp.MustCompile(`(?i)^(files|failing tests|check):$`)

// carveEffortLine is the `Effort: N` line of a sliver block (S1544); the value
// is read and checked in ParseCarve.
var carveEffortLine = regexp.MustCompile(`(?i)^effort:\s*(.*)$`)

// carveTitleNumber is the "1." or "2)" a role may put before a sliver's title.
var carveTitleNumber = regexp.MustCompile(`^\d+[.)]\s*`)

// carvePathSpan is the first backticked path of a Files bullet and the anchor
// that may follow its closing backtick, including a comma list of ranges.
var carvePathSpan = regexp.MustCompile("`([^`]+)`(:\\d[\\d,-]*)?")

// carveAnchorStart is the first colon of a path that is followed by a digit.
var carveAnchorStart = regexp.MustCompile(`:\d`)

// carveAnchor is the only anchor slicer reads: `:N` or `:N-M`.
var carveAnchor = regexp.MustCompile(`^:\d+(?:-\d+)?$`)

// carvePath is the path of a Files bullet: the first backticked span with its
// anchor, or the bullet itself when it has none. An anchor that is not `:N` or
// `:N-M`, such as a comma list of ranges, is cut off, so only the path remains.
func carvePath(item string) string {
	path := strings.TrimSpace(strings.Trim(item, "`"))
	if m := carvePathSpan.FindStringSubmatch(item); m != nil {
		path = strings.TrimSpace(m[1]) + m[2]
	}
	loc := carveAnchorStart.FindStringIndex(path)
	if loc == nil || carveAnchor.MatchString(path[loc[0]:]) {
		return path
	}
	return path[:loc[0]]
}

// ParseCarve reads the carve role's report: a `## Slivers` section of
// `### N. Title` blocks, each with Files, Failing tests and Check lists, and
// the shared `## Owner needed` section. A sliver has a title, one or two files,
// a failing test and a check. An Owner needed section that is not "none" means
// the role did not carve, and its text is the error.
func ParseCarve(text string) ([]CarvedSliver, error) {
	text, _ = splitToolFeedback("", text) // advisory, no part of the carve
	owner, ok := section(text, ownerHeading)
	if !ok {
		return nil, errors.New("the carve report has no `## Owner needed` section")
	}
	if o := SpecOwnerText(owner); o != "" {
		return nil, fmt.Errorf("the carve role did not carve; it needs an answer first: %s", o)
	}
	body, ok := section(text, "## Slivers")
	if !ok {
		return nil, errors.New("the carve report has no `## Slivers` section")
	}
	var out []CarvedSliver
	var list *[]string
	var badEffort []string // per sliver: the `Effort:` line that is not 1 or 2 (S1544)
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "### "):
			title := strings.TrimSpace(carveTitleNumber.ReplaceAllString(strings.TrimSpace(strings.TrimPrefix(line, "### ")), ""))
			out = append(out, CarvedSliver{Title: strings.Join(strings.Fields(title), " "), Effort: 1})
			list = nil
			badEffort = append(badEffort, "")
		case len(out) == 0:
			continue
		case carveEffortLine.MatchString(trimmed):
			cur := &out[len(out)-1]
			switch value := strings.TrimSpace(carveEffortLine.FindStringSubmatch(trimmed)[1]); value {
			case "1":
				cur.Effort = 1
			case "2":
				cur.Effort = 2
			default:
				badEffort[len(out)-1] = "Effort: " + value
			}
			list = nil
		case carveLabel.MatchString(trimmed):
			cur := &out[len(out)-1]
			switch strings.ToLower(trimmed) {
			case "files:":
				list = &cur.Files
			case "failing tests:":
				list = &cur.Tests
			default:
				list = &cur.Checks
			}
		case list != nil && listMarker.MatchString(trimmed):
			item := strings.Join(strings.Fields(listMarker.ReplaceAllString(trimmed, "")), " ")
			if list == &out[len(out)-1].Files {
				item = carvePath(item)
			}
			if item != "" {
				*list = append(*list, item)
			}
		}
	}
	if len(out) == 0 {
		return nil, errors.New("the carve report has no sliver: a `## Slivers` section needs `### N. Title` blocks")
	}
	for i, sl := range out {
		switch {
		case sl.Title == "":
			return nil, fmt.Errorf("sliver %d has no title", i+1)
		case badEffort[i] != "":
			return nil, fmt.Errorf("sliver %d (%s) has `%s`: its Effort is 1 or 2", i+1, sl.Title, badEffort[i])
		case len(sl.Files) == 0:
			return nil, fmt.Errorf("sliver %d (%s) has no Files: it needs one or two files", i+1, sl.Title)
		case len(sl.Files) > 2:
			return nil, fmt.Errorf("sliver %d (%s) has %d files: a sliver has one or two files", i+1, sl.Title, len(sl.Files))
		case len(sl.Tests) == 0:
			return nil, fmt.Errorf("sliver %d (%s) has no Failing tests", i+1, sl.Title)
		case len(sl.Checks) == 0:
			return nil, fmt.Errorf("sliver %d (%s) has no Check", i+1, sl.Title)
		}
	}
	return out, nil
}

// ErrCarveEffort is what CarveEffortCheck wraps: a carve with a sliver of
// effort 2 cannot be filed for a local implementer (S1544; adj 1087, rule u6).
var ErrCarveEffort = errors.New("a carved sliver is effort 2")

// CarveEffortCheck keeps the slivers of item only when every one is effort 1
// (rule u6; S1544, adj 1087). Otherwise it returns an error that wraps
// ErrCarveEffort and names each effort 2 sliver by number and title; nothing is
// filed for it.
func CarveEffortCheck(item string, slivers []CarvedSliver) error {
	var heavy []string
	for i, sl := range slivers {
		if sl.Effort > 1 {
			heavy = append(heavy, fmt.Sprintf("sliver %d (%s)", i+1, sl.Title))
		}
	}
	if len(heavy) == 0 {
		return nil
	}
	verb := "is"
	if len(heavy) > 1 {
		verb = "are"
	}
	return carveEffortError{fmt.Sprintf("%s cannot be carved for a local implementer: %s %s effort 2; rule u6 keeps slivers only when every sliver is effort 1 (adj 1087). Pick a cloud implementer for it.", item, strings.Join(heavy, ", "), verb)}
}

// carveEffortError carries the finding's exact text and matches ErrCarveEffort.
type carveEffortError struct{ msg string }

func (e carveEffortError) Error() string        { return e.msg }
func (e carveEffortError) Is(target error) bool { return target == ErrCarveEffort }

// FileSlivers files every carved sliver under its parent in one published
// commit, at size S and effort 1 (rule u6): `slicer add TITLE --parent PARENT
// --size S --effort 1`, then `slicer promote` with the Files, Failing tests
// and Check sections. The add key is the sliver's filing identity, so filing
// again returns the items the first call filed. A failure files none of them.
// It returns the ids in sliver order and the publish warning, when the main
// checkout was not fast-forwarded after a push.
func FileSlivers(ctx context.Context, d Deps, proj registry.Project, parent string, slivers []CarvedSliver, tempDir string) ([]string, string, error) {
	type pending struct {
		title string
		key   string
		file  string
	}
	var todo []pending
	for i, sl := range slivers {
		title := strings.Join(strings.Fields(sl.Title), " ")
		identity, _ := json.Marshal([]any{proj.Path, parent, i + 1, title, sl.Files})
		sum := sha256.Sum256(identity)
		var b strings.Builder
		fmt.Fprintf(&b, "## %s\n\n### Why\n\nA sliver of %s, carved by ork's spec check row so that a local implementer can do it alone (rule u6: one or two files, effort 1). It runs with its siblings in %s's worktree: `ork run %s --slivers`.\n\n", title, parent, parent, parent)
		b.WriteString("### Files\n\n")
		for _, f := range sl.Files {
			fmt.Fprintf(&b, "- `%s`\n", f)
		}
		b.WriteString("\n### Failing tests\n\n")
		for _, t := range sl.Tests {
			fmt.Fprintf(&b, "- %s\n", t)
		}
		b.WriteString("\n### Check\n\n")
		for _, c := range sl.Checks {
			fmt.Fprintf(&b, "- %s\n", c)
		}
		f, err := os.CreateTemp(tempDir, "sliver-*.md")
		if err != nil {
			for _, p := range todo {
				os.Remove(p.file)
			}
			return nil, "", err
		}
		_, werr := f.WriteString(b.String())
		cerr := f.Close()
		if err := errors.Join(werr, cerr); err != nil {
			os.Remove(f.Name())
			for _, p := range todo {
				os.Remove(p.file)
			}
			return nil, "", err
		}
		defer os.Remove(f.Name())
		todo = append(todo, pending{title: title, key: fmt.Sprintf("ork-sliver-%x", sum[:8]), file: f.Name()})
	}
	res, err := publishFiling(ctx, d, proj, func(ctx context.Context, w runrec.Writer, wt, _ string) (publishOutcome, string, error) {
		var ids []string
		for _, p := range todo {
			added, err := d.Slicer.AddItem(ctx, w, wt, slicercli.AddSpec{Title: p.title, Parent: parent, Key: p.key, Size: "S", Effort: 1})
			if err != nil {
				return publishOutcome{}, "", fmt.Errorf("slicer add: %w", err)
			}
			if !(added.Existing && added.HasSlice) {
				if err := d.Slicer.Promote(ctx, w, wt, added.ID, p.file); err != nil {
					return publishOutcome{}, "", fmt.Errorf("sliver %q: its sections failed: slicer promote: %w", p.title, err)
				}
			}
			ids = append(ids, added.ID)
		}
		return publishOutcome{IDs: ids}, "Slivers of " + parent + ": " + strings.Join(ids, ", "), nil
	})
	if err != nil {
		return nil, "", err
	}
	return res.IDs, res.Warning, nil
}
