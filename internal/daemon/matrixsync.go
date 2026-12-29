// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// The role matrix pin (S2210; adj 1455, adj 1457). A pinned project follows the
// role matrix of the registered project ork: the sync copies ork's matrix into
// it, through the copy planner's sync form, at the start of an autopilot pass
// and before a launch, and commits the matrix files. A matrix edited in the
// project is never overwritten: the project is marked drifted until the owner
// unpins it or re-syncs it.

// matrixSource is the registered project whose matrix every pinned project
// follows (adj 1455; adj 24: no separate master matrix).
const matrixSource = "ork"

// matrixFiles are the two files of a role matrix: slicer's matrix and its render.
var matrixFiles = []string{".slicer/relay-roles.json", ".slicer/render/RELAY-ROLES.md"}

// The MatrixPin values ork status and projects list show for a project whose
// matrix is not synced from ork (S2210).
const (
	MatrixPinUnpinned = "unpinned"
	MatrixPinDrifted  = "drifted"
)

// MatrixSetPinParams pins a project's role matrix to ork's (Pinned) or unpins
// it. A change clears the mark and the drift, so the next sync follows the
// first-sync rule (S2210, adj 1457).
type MatrixSetPinParams struct {
	Project string `json:"project"`
	Pinned  bool   `json:"pinned"`
}

// MatrixSetPinResult is the project's pin after the change.
type MatrixSetPinResult struct {
	Project string `json:"project"`
	Pinned  bool   `json:"pinned"`
}

// MatrixResyncParams re-syncs a project's role matrix from ork's, overwriting its
// edits (S2210, adj 1457). DryRun previews it. A write binds to the digest the
// preview showed (Expect): another digest is refused with CodeStalePreview.
type MatrixResyncParams struct {
	Project string `json:"project"`
	DryRun  bool   `json:"dry_run,omitempty"`
	Expect  string `json:"expect,omitempty"`
}

// MatrixResyncResult is the preview of a re-sync, or what it did. Uncommitted
// lists the matrix files with uncommitted edits, which a write commits first.
type MatrixResyncResult struct {
	Project     string           `json:"project"`
	Status      string           `json:"status"`
	Steps       []MatrixCopyStep `json:"steps,omitempty"`
	Digest      string           `json:"digest,omitempty"`
	Warnings    []string         `json:"warnings,omitempty"`
	Uncommitted []string         `json:"uncommitted,omitempty"`
}

// changeRegisteredProject changes one registered project and saves the registry. It holds
// regMu and the run manager's lock, as autoSet does (S2210).
func (d *Daemon) changeRegisteredProject(name string, change func(*registry.Project)) error {
	d.regMu.Lock()
	defer d.regMu.Unlock()
	f, err := d.loadRegistry()
	if err != nil {
		return err
	}
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	i := slices.IndexFunc(f.Projects, func(p registry.Project) bool { return p.Name == name })
	if i < 0 {
		return notFound(name, f)
	}
	change(&f.Projects[i])
	if err := registry.Save(d.registryPath(), f); err != nil {
		return &ipc.Error{Code: CodeRegistry, Message: err.Error()}
	}
	d.runs.lastRegistry = f
	return nil
}

// storeMatrixMark stores the mark of a project's matrix and clears its drift
// (S2210, adj 1457).
func (d *Daemon) storeMatrixMark(name, mark string) error {
	return d.changeRegisteredProject(name, func(p *registry.Project) {
		p.MatrixMark = mark
		p.MatrixDrifted = false
	})
}

// matrixMark is the digest of the rows and rules of a matrix that come from ork:
// it leaves out the rows the project's own spec check and UI pass name and the
// rules that name a check row, so an edit to those does not drift the matrix
// (S2210, adj 537, adj 1457).
func matrixMark(proj registry.Project, m *slicercli.Matrix) string {
	spec, ui := checkRowSets(proj, m.Rules)
	var rows []plannedRow
	for _, r := range m.Rows {
		if !slices.Contains(spec, r.ID) && !slices.Contains(ui, r.ID) {
			rows = append(rows, plannedRow{id: r.ID, row: r})
		}
	}
	var rules []plannedRule
	for _, r := range m.Rules {
		if !ruleNamesCheckRow(r) {
			rules = append(rules, plannedRule{id: r.ID, text: r.Text})
		}
	}
	return rowsDigest(rows, rules)
}

// matrixBusy says why a project's checkout cannot take a role matrix write now,
// or "" when it can: a run of the project is landing, or the checkout is not on
// main with no merge in progress (S2210). The caller holds the main lock.
func (d *Daemon) matrixBusy(ctx context.Context, proj registry.Project) (string, error) {
	reason, err := engine.MatrixCheckoutReason(ctx, engine.PlainGit(d.runDeps(proj)), proj.Path, defaultBaseBranch)
	if err != nil || reason != "" {
		return reason, err
	}
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	stored, err := d.runs.deps.Store.List()
	if err != nil {
		return "", err
	}
	for _, run := range stored {
		rec := run.Snapshot()
		if r := d.runs.runs[rec.ID]; r != nil && r.engine != nil {
			rec = r.engine.Snapshot()
		}
		if rec.Project == proj.Name && rec.State == runrec.StateLand {
			return fmt.Sprintf("run %s of %s is landing", rec.ID, proj.Name), nil
		}
	}
	return "", nil
}

// matrixSync syncs the role matrix of the named project from ork's (S2210, adj
// 1455, adj 1457). It returns why it did not write, "" when it wrote or had
// nothing to change: a unpinned, drifted, busy or spec-locked project is a
// reason, not an error. It returns an error when the sync failed.
func (d *Daemon) matrixSync(ctx context.Context, name string) (string, error) {
	f, err := d.loadRegistry()
	if err != nil {
		return "", err
	}
	proj, ok := find(f, name)
	if !ok {
		return "", notFound(name, f)
	}
	src, hasSrc := find(f, matrixSource)
	switch {
	case proj.Name == matrixSource, proj.MatrixUnpinned, !hasSrc:
		// Nothing to sync (adj 1455): ork's own matrix, an unpinned project, or a
		// registry with no source. Not a reason, so no launch note.
		return "", nil
	case proj.MatrixDrifted:
		return driftReason(name), nil
	}
	// The spec lock and the main lock are taken without waiting, so a sync never
	// holds up a spec check or a landing; both are held through the commit.
	if !d.runs.specMu.TryLock() {
		return "a spec check, spec answer or spec draft on " + name + " holds the spec lock", nil
	}
	defer d.runs.specMu.Unlock()
	release, ok, err := engine.TryLockMainCheckout(ctx, engine.PlainGit(d.runDeps(proj)), proj.Path)
	if err != nil {
		return "", err
	}
	if !ok {
		return "the main checkout of " + name + " is in use", nil
	}
	defer release()
	if reason, err := d.matrixBusy(ctx, proj); err != nil || reason != "" {
		return reason, err
	}
	return d.matrixSyncHeld(ctx, src, proj)
}

// driftReason is the reason a drifted project's sync gives (S2210, adj 1455).
func driftReason(name string) string {
	return name + " differs from ork's and is not synced: take ork's with ork roles matrix resync " + name + ", or keep this one with ork roles matrix unpin " + name
}

// matrixSyncHeld is matrixSync with the locks held. It dry-runs the copy of
// ork's matrix; with nothing to change it stores the mark. Otherwise it writes
// only when the stored mark is the matrix's own, and marks the project drifted
// when not (adj 1457). A project with no matrix gets slicer's example first,
// which the sync replaces; a failed sync removes it again.
func (d *Daemon) matrixSyncHeld(ctx context.Context, src, proj registry.Project) (string, error) {
	slicer := d.runDeps(proj).Slicer
	git := engine.PlainGit(d.runDeps(proj))
	// The paths changed before this sync, which it does not commit (S2210).
	before, err := engine.ChangedPaths(ctx, git, proj.Path)
	if err != nil {
		return "", err
	}
	source, err := slicer.RelayMatrix(ctx, src.Path)
	if err != nil {
		return "", err
	}
	created := false
	target, err := slicer.RelayMatrix(ctx, proj.Path)
	if err != nil {
		var tool *clirun.ToolError
		if !errors.As(err, &tool) || tool.Code != "no_relay_roles" {
			return "", err
		}
		if err := slicer.RelayRolesInit(ctx, runrec.Writer{}, proj.Path); err != nil {
			return "", err
		}
		created = true
		target = &slicercli.Matrix{}
	}
	out := &MatrixCopyProject{Project: proj.Name}
	job, err := d.dryCopy(ctx, src, source, proj, target, out, copyBinding{}, true)
	if err != nil {
		if created {
			removeExampleMatrix(proj.Path)
		}
		return "", err
	}
	if job == nil {
		if created {
			// ork's matrix is empty too: the example goes, and the project has none.
			removeExampleMatrix(proj.Path)
			return "ork's role matrix has no rows or rules to copy", nil
		}
		return "", d.storeMatrixMark(proj.Name, matrixMark(proj, target))
	}
	mark := matrixMark(proj, target)
	if !created && (proj.MatrixMark == "" || proj.MatrixMark != mark) {
		if err := d.changeRegisteredProject(proj.Name, func(p *registry.Project) { p.MatrixDrifted = true }); err != nil {
			return "", err
		}
		return driftReason(proj.Name), nil
	}
	if _, err := copyApply(ctx, slicer, proj.Path, job.set, false); err != nil {
		if created {
			removeExampleMatrix(proj.Path)
		}
		return "", err
	}
	after, err := slicer.RelayMatrix(ctx, proj.Path)
	if err != nil {
		return "", err
	}
	// The mark is stored before the commit, so a failed commit keeps it (adj 1457).
	if err := d.storeMatrixMark(proj.Name, matrixMark(proj, after)); err != nil {
		return "", err
	}
	return "", d.commitMatrix(ctx, git, proj.Path, before)
}

// commitMatrix commits the matrix sync's paths: see matrixCommitSet (S2210).
func (d *Daemon) commitMatrix(ctx context.Context, git engine.GitFunc, root string, before []string) error {
	changed, err := engine.ChangedPaths(ctx, git, root)
	if err != nil {
		return err
	}
	paths := matrixCommitSet(before, changed)
	if len(paths) == 0 {
		return nil
	}
	return engine.CommitMatrixPaths(ctx, git, root, paths, engine.MatrixSyncSubject)
}

// matrixCommitSet is the paths a sync commits: the two matrix files, when they
// changed, and every other path that was clean before the write and changed
// after it. A path that was already changed, apart from the matrix files, is left
// alone (S2210).
func matrixCommitSet(before, after []string) []string {
	var out []string
	for _, p := range after {
		if slices.Contains(matrixFiles, p) || !slices.Contains(before, p) {
			if !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	slices.Sort(out)
	return out
}

// removeExampleMatrix deletes the matrix file and render that slicer's init made,
// so the project has no matrix again (S2210, adj 1455).
func removeExampleMatrix(root string) {
	for _, rel := range matrixFiles {
		_ = os.Remove(filepath.Join(root, rel))
	}
}

// matrixUncommitted lists the matrix files with uncommitted changes.
func matrixUncommitted(changed []string) []string {
	var out []string
	for _, p := range changed {
		if slices.Contains(matrixFiles, p) {
			out = append(out, p)
		}
	}
	return out
}

// matrixSetPin pins or unpins a project's role matrix (S2210, adj 1455, adj
// 1457). Unpin clears the mark and the drift. Pin clears all three keys, so the
// next sync follows the first-sync rule. The project ork is not pinned.
func (d *Daemon) matrixSetPin(p MatrixSetPinParams) (MatrixSetPinResult, error) {
	if p.Project == "" {
		return MatrixSetPinResult{}, badParams(errors.New("matrix.set-pin needs a project"))
	}
	if p.Project == matrixSource {
		return MatrixSetPinResult{}, &ipc.Error{Code: CodeRefused, Message: "the project " + matrixSource + " is the source of the role matrix and is not pinned to anything"}
	}
	err := d.changeRegisteredProject(p.Project, func(proj *registry.Project) {
		proj.MatrixUnpinned = !p.Pinned
		proj.MatrixMark = ""
		proj.MatrixDrifted = false
	})
	if err != nil {
		return MatrixSetPinResult{}, err
	}
	return MatrixSetPinResult{Project: p.Project, Pinned: p.Pinned}, nil
}

// matrixResync re-syncs a project's role matrix from ork's, overwriting its edits
// (S2210, adj 1457). It refuses the project ork, an unpinned project and a busy
// checkout, in a dry run too. A write first checks the preview's digest, then
// commits the uncommitted matrix files, applies, commits and stores the mark,
// which clears the drift.
func (d *Daemon) matrixResync(ctx context.Context, p MatrixResyncParams) (*MatrixResyncResult, error) {
	if p.Project == "" {
		return nil, badParams(errors.New("matrix.resync needs a project"))
	}
	f, err := d.loadRegistry()
	if err != nil {
		return nil, err
	}
	proj, ok := find(f, p.Project)
	if !ok {
		return nil, notFound(p.Project, f)
	}
	src, hasSrc := find(f, matrixSource)
	refuse := func(message string) error { return &ipc.Error{Code: CodeRefused, Message: message} }
	switch {
	case proj.Name == matrixSource:
		return nil, refuse("the project " + matrixSource + " is the source of the role matrix; there is nothing to re-sync")
	case proj.MatrixUnpinned:
		return nil, refuse("the role matrix of " + proj.Name + " is unpinned: pin it again with ork roles matrix pin " + proj.Name + " to re-sync it")
	case !hasSrc:
		return nil, refuse("no project named " + matrixSource + " is registered")
	}
	if !d.runs.specMu.TryLock() {
		return nil, refuse("a spec check, spec answer or spec draft on " + proj.Name + " holds the spec lock")
	}
	defer d.runs.specMu.Unlock()
	git := engine.PlainGit(d.runDeps(proj))
	release, ok, err := engine.TryLockMainCheckout(ctx, git, proj.Path)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, refuse("the main checkout of " + proj.Name + " is in use")
	}
	defer release()
	if reason, err := d.matrixBusy(ctx, proj); err != nil {
		return nil, err
	} else if reason != "" {
		return nil, refuse(reason)
	}
	slicer := d.runDeps(proj).Slicer
	source, err := slicer.RelayMatrix(ctx, src.Path)
	if err != nil {
		return nil, err
	}
	target, err := slicer.RelayMatrix(ctx, proj.Path)
	if err != nil {
		return nil, err
	}
	out := &MatrixCopyProject{Project: proj.Name}
	// A write binds to the digest the preview showed; an empty one never matches.
	bind := copyBinding{digest: p.Expect, digestBound: !p.DryRun}
	job, err := d.dryCopy(ctx, src, source, proj, target, out, bind, true)
	if err != nil {
		return nil, err
	}
	res := &MatrixResyncResult{Project: proj.Name, Status: CopyUnchanged, Steps: out.Steps, Digest: out.Digest, Warnings: out.Warnings}
	if job != nil {
		res.Status = CopyWouldChange
	}
	changed, err := engine.ChangedPaths(ctx, git, proj.Path)
	if err != nil {
		return nil, err
	}
	res.Uncommitted = matrixUncommitted(changed)
	if p.DryRun {
		return res, nil
	}
	if len(res.Uncommitted) > 0 {
		if err := engine.CommitMatrixPaths(ctx, git, proj.Path, res.Uncommitted, "Tracking edits on main before matrix re-sync of "+proj.Name); err != nil {
			return nil, err
		}
	}
	if job == nil {
		return res, d.storeMatrixMark(proj.Name, matrixMark(proj, target))
	}
	before, err := engine.ChangedPaths(ctx, git, proj.Path)
	if err != nil {
		return nil, err
	}
	if _, err := copyApply(ctx, slicer, proj.Path, job.set, false); err != nil {
		return nil, err
	}
	res.Status = CopyChanged
	after, err := slicer.RelayMatrix(ctx, proj.Path)
	if err != nil {
		return nil, err
	}
	if err := d.storeMatrixMark(proj.Name, matrixMark(proj, after)); err != nil {
		return nil, err
	}
	return res, d.commitMatrix(ctx, git, proj.Path, before)
}

// withMatrixNote adds a role matrix note to a message (S2210, adj 1457): the
// launch goes on, and the owner reads why the matrix was not synced.
func withMatrixNote(message, note string) string {
	if note == "" {
		return message
	}
	if message == "" {
		return "role matrix: " + note
	}
	return message + "; role matrix: " + note
}

// matrixSyncNote runs the sync before a plan or a launch and returns its note:
// why it did not write, or its error. A note never stops the launch (S2210, adj
// 1457).
func (d *Daemon) matrixSyncNote(ctx context.Context, project string) string {
	reason, err := d.matrixSync(ctx, project)
	if err != nil {
		return "sync failed: " + strings.TrimSpace(ipc.ErrorOf(err).Message)
	}
	return reason
}

// matrixPinOf is the MatrixPin a project's status shows (S2210): unpinned or
// drifted, empty when the matrix follows ork's.
func matrixPinOf(p registry.Project) string {
	switch {
	case p.MatrixDrifted:
		return MatrixPinDrifted
	case p.MatrixUnpinned:
		return MatrixPinUnpinned
	}
	return ""
}
