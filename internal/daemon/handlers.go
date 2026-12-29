// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

func (d *Daemon) registryPath() string {
	if d.cfg.RegistryPath != "" {
		return d.cfg.RegistryPath
	}
	p, _ := registry.DefaultPath()
	return p
}

// loadRegistry reads the registry without creating it.
func (d *Daemon) loadRegistry() (*registry.File, error) {
	f, err := registry.Load(d.registryPath())
	if err != nil {
		return nil, &ipc.Error{Code: CodeRegistry, Message: err.Error()}
	}
	return f, nil
}

func badParams(err error) error {
	return &ipc.Error{Code: CodeBadParams, Message: "bad params: " + err.Error()}
}

// decode reads params into v, refusing keys v does not name. Missing params
// leave v as it is.
func decode(params json.RawMessage, v any) error {
	if len(params) == 0 || string(params) == "null" {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(params))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return badParams(err)
	}
	return nil
}

// PruneParams selects final runs last updated before Before.
type PruneParams struct {
	Before time.Time `json:"before"`
	DryRun bool      `json:"dry_run"`
}

func (d *Daemon) handle(ctx context.Context, method string, params json.RawMessage) (any, error) {
	switch method {
	case "run.prune":
		var p PruneParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		if p.Before.IsZero() {
			return nil, badParams(fmt.Errorf("before is required"))
		}
		d.runs.mu.Lock()
		defer d.runs.mu.Unlock()
		return d.runs.deps.Store.PruneTmp(p.Before, p.DryRun)
	case MethodSpecPermission:
		var p SpecPermissionParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.specPermission(ctx, p)
	case MethodToolApprove:
		var p ApprovalParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.approveTool(ctx, p)
	case MethodRelayAnswer:
		var p RelayAnswerParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.relayAnswer(ctx, p)
	case MethodAdjAnswer:
		var p AdjAnswerParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.adjAnswer(ctx, p)
	case MethodAdjAsk:
		var p AdjAskParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.adjAsk(ctx, p)
	case MethodTrackingCommit:
		var p TrackingCommitParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.trackingCommit(ctx, p)
	case MethodProjectRefile:
		var p RefileParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.projectRefile(ctx, p)
	case MethodProjectWake:
		var p WakeParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.projectWake(ctx, p)
	case MethodWaveStart:
		var p WaveStartParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.startWave(ctx, p)
	case MethodWaveDefine:
		var p WaveDefineParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.waveDefine(ctx, p)
	case MethodWaveList:
		var p WaveListParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.waveList(ctx, p)
	case MethodWaveRm:
		var p WaveRmParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.waveRm(p)
	case MethodWaveStop:
		var p WaveAction
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.stopWave(ctx, p)
	case MethodWaveApprove:
		var p WaveAction
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.approveWave(ctx, p)
	case MethodWaveSuggest:
		var p WaveSuggestParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.waveSuggest(ctx, p)
	case MethodWaveOverlap:
		var p WaveOverlapParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.waveOverlap(ctx, p)
	case MethodRolesMatrix:
		var p RolesMatrixParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.rolesMatrix(ctx, p)
	case MethodMatrixEdit:
		var p MatrixEditParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.matrixEdit(ctx, p)
	case MethodMatrixApply:
		var p MatrixApplyParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.matrixApply(ctx, p)
	case MethodMatrixCopy:
		var p MatrixCopyParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.matrixCopy(ctx, p)
	case MethodMatrixSetPin:
		var p MatrixSetPinParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.matrixSetPin(p)
	case MethodMatrixResync:
		var p MatrixResyncParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.matrixResync(ctx, p)
	case MethodSpecCheck:
		var p SpecCheckParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.specCheck(ctx, p)
	case MethodSpecAnswer:
		var p SpecAnswerParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.specAnswer(ctx, p)
	case MethodSpecDraft:
		var p SpecDraftParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.specDraft(ctx, p)
	case MethodSpecDraftApply:
		var p SpecDraftApplyParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.specDraftApply(ctx, p)
	case MethodDaemonInfo:
		return DaemonInfoResult{BuildID: d.cfg.BuildID}, nil
	case MethodDaemonDrain:
		return d.startDrain(ctx)
	case MethodDaemonStop:
		var p StopParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.stopDaemon(p)
	case MethodRunCleanup:
		var p RunAction
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return nil, d.cleanupRun(ctx, p)
	case MethodRunLandCheck, MethodRunDismiss, MethodRunPlan, MethodRunStart, MethodRunApprove, MethodRunStop, MethodRunAnswer, MethodRunRetry, MethodRunFile, MethodRunFix, MethodRunCheck, MethodRunRender, MethodRunReport, MethodRunShow, MethodRunEndLedger:
		return d.handleRun(ctx, method, params)
	case MethodStatus:
		var p StatusParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.status(ctx, p)
	case MethodItemNew:
		var p ItemNewParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.itemNew(ctx, p)
	case MethodFeedbackFile:
		var p FeedbackFileParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.feedbackFile(ctx, p)
	case MethodFeedbackInbox:
		return d.feedbackInbox()
	case MethodFeedbackAccept:
		var p FeedbackKeyParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.feedbackAccept(ctx, p)
	case MethodFeedbackMerge:
		var p FeedbackMergeParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.feedbackMerge(p)
	case MethodFeedbackDrop:
		var p FeedbackKeyParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.feedbackDrop(p)
	case MethodFeedbackConsolidate:
		var p FeedbackConsolidateParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.feedbackConsolidate(ctx, p)
	case MethodItemPark, MethodItemUnpark:
		var p ItemParkParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		if method == MethodItemPark {
			return d.itemPark(ctx, p)
		}
		return d.itemUnpark(ctx, p)
	case MethodItemMove:
		var p ItemMoveParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.itemMove(ctx, p)
	case MethodItemNote:
		var p ItemNoteParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.itemNote(ctx, p)
	case MethodItemShow:
		var p ItemShowParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.itemShow(ctx, p)
	case MethodSnapshot:
		var p SnapshotParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.snapshot(ctx, p)
	case MethodSubscribe:
		var p SubscribeParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.subscribe(ctx, p)
	case MethodRefresh:
		var p RefreshParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.refresh(ctx, p)
	case MethodProjectsList:
		f, err := d.loadRegistry()
		if err != nil {
			return nil, err
		}
		// The result masks vendor_env values; the registry keeps them (S192, adj 701).
		masked := make([]registry.Project, len(f.Projects))
		for i, p := range f.Projects {
			masked[i] = p.WithMaskedVendorEnv()
		}
		return ProjectsResult{Projects: nonNil(masked), Unavailable: d.unavailableProjects(f)}, nil
	case MethodProjectsAdd:
		var p AddProjectParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.addProject(ctx, p)
	case MethodProjectsRm:
		var p RemoveProjectParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return nil, d.removeProject(p.Name)
	case MethodProjectSetup:
		var p ProjectSetupParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.projectSetup(ctx, p)
	case MethodProjectsSet:
		var p SetProjectParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.setProject(ctx, p)
	case MethodProjectsShow:
		var p ProjectsShowParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.showProject(ctx, p)
	case MethodStatsFriction:
		var p FrictionParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.statsFriction(ctx, p)
	case MethodStatsUsage:
		var p UsageParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.statsUsage(ctx, p)
	case MethodStatsScore:
		var p ScoreParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.statsScore(ctx, p)
	case MethodStatsTrial:
		var p TrialParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.statsTrial(ctx, p)
	case MethodHandoffSave:
		var p HandoffSaveParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.handoffSave(ctx, p)
	case MethodHandoffNote:
		var p HandoffNoteParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.handoffNote(p)
	case MethodVendorsList:
		return d.listVendors()
	case MethodVendorsSet:
		var p SetVendorParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.setVendor(p)
	case MethodSettingsGet:
		return d.getSettings()
	case MethodSettingsSet:
		var p SetSettingsParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.setSettings(p)
	case MethodAutoSet:
		var p AutoSetParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.autoSet(p)
	case MethodAutoStatus:
		return d.autoStatus()
	case MethodAutoPass:
		var p AutoPassParams
		if err := decode(params, &p); err != nil {
			return nil, err
		}
		return d.autoPassNow(ctx, p)
	}
	return nil, &ipc.Error{Code: CodeUnknownMethod, Message: "unknown method " + method}
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// NoProjectsGuide tells an owner how to register the first project.
const NoProjectsGuide = "no projects: run ork projects add PATH (or run ork to add one in the TUI)"

func notFound(name string, f *registry.File) error {
	if f != nil && len(f.Projects) == 0 {
		return &ipc.Error{Code: CodeNotFound, Message: NoProjectsGuide}
	}
	return &ipc.Error{Code: CodeNotFound, Message: fmt.Sprintf("no project named %q", name)}
}

func find(f *registry.File, name string) (registry.Project, bool) {
	for _, p := range f.Projects {
		if p.Name == name {
			return p, true
		}
	}
	return registry.Project{}, false
}

func (d *Daemon) snapshot(ctx context.Context, p SnapshotParams) (*SnapshotResult, error) {
	f, err := d.loadRegistry()
	if err != nil {
		return nil, err
	}
	proj, ok := find(f, p.Project)
	if !ok {
		for _, group := range d.unavailableProjects(f) {
			if group.Name == p.Project {
				return &SnapshotResult{Unavailable: true, Project: registry.Project{Name: group.Name}, EngineRuns: group.EngineRuns}, nil
			}
		}
		return nil, notFound(p.Project, f)
	}
	s := d.snapshotOf(ctx, proj)
	if reader, ok := d.cfg.Source.(source.BoardReader); ok {
		s.BoardRuns = reader.BoardRuns(ctx, proj)
	}
	now := d.cfg.Clock.Now()
	selfHost, behindMain := d.projectBuild(ctx, proj)
	return &SnapshotResult{
		DaemonBuild:     d.cfg.BuildID,
		SelfHost:        selfHost,
		BehindMain:      behindMain,
		Rebuild:         d.rebuildStatus(proj),
		RolesRunning:    d.cfg.WaveRunning() || d.busyRuns(),
		VendorsOut:      d.vendorsOut(),
		Project:         s.Project.WithMaskedVendorEnv(), // the registry keeps the values (S679, adj 701)
		EngineRuns:      s.EngineRuns,
		EngineRunsError: s.EngineRunsError,
		Items:           partOf(s.Items, now),
		Deps:            partOf(s.Deps, now),
		Goals:           partOf(s.Goals, now),
		Runs:            partOf(s.Runs, now),
		BoardRuns:       partOf(s.BoardRuns, now),
		Open:            partOf(s.Open, now),
		Decided:         partOf(s.Decided, now),
	}, nil
}

func (d *Daemon) status(ctx context.Context, p StatusParams) (*StatusResult, error) {
	f, err := d.loadRegistry()
	if err != nil {
		return nil, err
	}
	projects := f.Projects
	unavailable := d.unavailableProjects(f)
	if p.Project != "" {
		proj, ok := find(f, p.Project)
		if !ok {
			projects = nil
			found := false
			for _, group := range unavailable {
				if group.Name == p.Project {
					found = true
				}
			}
			if !found {
				return nil, notFound(p.Project, f)
			}
		} else {
			projects = []registry.Project{proj}
		}
	}
	snaps := make([]source.Snapshot, len(projects))
	var wg sync.WaitGroup
	for i, proj := range projects {
		wg.Add(1)
		go func() {
			defer wg.Done()
			snaps[i] = d.snapshotOf(ctx, proj)
			if reader, ok := d.cfg.Source.(source.BoardReader); ok {
				snaps[i].BoardRuns = reader.BoardRuns(ctx, proj)
			}
		}()
	}
	wg.Wait()

	now := d.cfg.Clock.Now()
	out := &StatusResult{BuildID: d.cfg.BuildID, RolesRunning: d.cfg.WaveRunning() || d.busyRuns(), VendorsOut: d.vendorsOut(), Projects: make([]ProjectStatus, 0, len(projects)), DaemonPath: os.Getenv("PATH")}
	d.runs.mu.Lock()
	slots := d.slotUseLocked(f)
	d.runs.mu.Unlock()
	out.Slots = &slots
	for i, s := range snaps {
		ps := projectStatus(projects[i], s, now)
		d.addSpecQuestions(ctx, projects[i], &ps)
		d.markOwnerBlockers(projects[i], &ps, s, slots.CloudUsed < slots.CloudCap)
		ps.SelfHost, ps.BehindMain = d.projectBuild(ctx, projects[i])
		ps.Rebuild = d.rebuildStatus(projects[i])
		out.Projects = append(out.Projects, ps)
	}
	for _, group := range unavailable {
		if p.Project == "" || group.Name == p.Project {
			out.Projects = append(out.Projects, group)
		}
	}
	return out, nil
}

// addSpecQuestions lists the open spec-check questions the daemon remembers
// for the project and counts each in NeedsYou (S340, adj 475). An item counts
// while its remembered check still matches the spec: the fingerprint is read
// from slicer outside the runs lock, and an item whose spec cannot be read is
// left out. An item that waits on an open adj record is left out too: that
// record is already in NeedsYou. The questions are the daemon's cache and are
// not saved (S143).
func (d *Daemon) addSpecQuestions(ctx context.Context, proj registry.Project, ps *ProjectStatus) {
	for _, s := range d.openSpecQuestions(ctx, proj) {
		ps.SpecQuestions = append(ps.SpecQuestions, SpecQuestions{Item: s.item, Keys: s.keys, List: "ork wave start " + proj.Name + " " + s.item + " --questions"})
		ps.NeedsYou += len(s.keys)
	}
}

// unavailableProjects keeps display-only groups apart from registered projects.
func (d *Daemon) unavailableProjects(f *registry.File) []ProjectStatus {
	d.runs.mu.Lock()
	stored, err := d.runs.deps.Store.List()
	if err != nil {
		fmt.Fprintf(os.Stderr, "unavailable runs: %v\n", err)
	}
	names := map[string]bool{}
	for _, run := range stored {
		rec := run.Snapshot()
		if m := d.runs.runs[rec.ID]; m != nil && m.engine == nil && !runrec.IsFinal(rec.State) {
			if _, registered := find(f, rec.Project); !registered {
				names[rec.Project] = true
			}
		}
	}
	d.runs.mu.Unlock()
	keys := make([]string, 0, len(names))
	for name := range names {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	var groups []ProjectStatus
	for _, name := range keys {
		var rows []EngineRun
		for _, row := range d.engineRuns(name) {
			if row.Unavailable {
				rows = append(rows, row)
			}
		}
		groups = append(groups, ProjectStatus{Name: name, Unavailable: true, NeedsYou: len(rows), EngineRuns: rows, ActiveRelays: []Relay{}})
	}
	return groups
}

func projectStatus(p registry.Project, s source.Snapshot, now time.Time) ProjectStatus {
	ps := ProjectStatus{
		BuildCommand: p.BuildCommand,
		Name:         p.Name,
		Path:         p.Path,
		Adj:          p.Adj,
		Muted:        p.Muted,
		NeedsYou:     len(s.Open.Value),
		ActiveRelays: []Relay{},
		EngineRuns:   s.EngineRuns,
		MatrixPin:    matrixPinOf(p),
	}
	for _, r := range s.Open.Value {
		rec := OpenRecord{ID: r.ID, Key: r.Key, Title: r.Title, Refs: slices.Clone(r.Refs)}
		for _, o := range r.Options {
			rec.Options = append(rec.Options, OpenOption{Label: o.Label, Summary: o.Summary})
		}
		if rr := r.Recommendation; rr != nil {
			rec.Recommendation = rr.Label
			if rec.Recommendation == "" {
				rec.Recommendation = rr.Text
			}
		}
		ps.Open = append(ps.Open, rec)
	}
	for _, r := range ps.EngineRuns {
		ps.NeedsYou += r.FindingNeeds(ps.EngineRuns...)
		if r.Section(ps.EngineRuns) == source.SectionNeeds {
			ps.NeedsYou++
		}
	}
	for _, it := range s.Items.Value {
		if slices.Contains(it.Fields.Flags, "needs-owner") {
			ps.Held = append(ps.Held, HeldItem{ID: it.ID, Title: it.Title})
			ps.NeedsYou++
		}
	}
	ps.Parts = map[string]PartState{
		"items": stateOf(s.Items, now),
		"goals": stateOf(s.Goals, now),
		"runs":  stateOf(s.Runs, now),
	}
	if p.Adj {
		ps.Parts["open"] = stateOf(s.Open, now)
		ps.Parts["decided"] = stateOf(s.Decided, now)
	}
	appendRelay := func(r slicercli.RelayRun) {
		relay := Relay{
			ID: r.ID, Items: nonNil(r.Items), State: r.State, Worktree: r.Worktree,
			BeganAt: r.BeganAt, UpdatedAt: r.UpdatedAt, Steps: r.Counts.Steps, Running: r.Counts.Running,
		}
		// Ledger order makes the working subagent win over its orchestrator.
		for _, step := range r.Steps {
			summary := RelayStep{Role: step.Role, Vendor: step.Vendor, Model: step.Model, Task: step.Task, Phase: step.Phase}
			switch step.Phase {
			case "start":
				relay.RunningStep = &summary
			case "fail":
				relay.FailedStep = &summary
			}
		}
		ps.ActiveRelays = append(ps.ActiveRelays, relay)
	}
	for _, r := range s.Runs.Value {
		appendRelay(r)
	}
	for _, r := range s.BoardRuns.Value {
		if r.State == "stale" {
			appendRelay(r)
		}
	}
	for _, part := range []struct {
		name string
		err  error
	}{
		{"items", s.Items.Err}, {"goals", s.Goals.Err}, {"runs", s.Runs.Err},
		{"open", s.Open.Err}, {"decided", s.Decided.Err},
	} {
		if part.err != nil {
			e := ipc.ErrorOf(part.err)
			ps.Errors = append(ps.Errors, PartError{Part: part.name, Code: e.Code, Message: e.Message})
		}
	}
	return ps
}

func (d *Daemon) addProject(ctx context.Context, p AddProjectParams) (registry.Project, error) {
	if !filepath.IsAbs(p.Path) {
		return registry.Project{}, &ipc.Error{Code: CodeInvalidPath, Message: fmt.Sprintf("path %q is not absolute", p.Path)}
	}
	path := filepath.Clean(p.Path)
	name := p.Name
	if name == "" {
		name = filepath.Base(path)
	}
	if name == string(filepath.Separator) {
		return registry.Project{}, &ipc.Error{Code: CodeInvalidPath, Message: fmt.Sprintf("path %q has no base name; pass a name", p.Path)}
	}
	if info, err := os.Stat(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return registry.Project{}, &ipc.Error{Code: CodeInvalidPath, Message: fmt.Sprintf("path %q does not exist", path)}
		}
		return registry.Project{}, &ipc.Error{Code: CodeInvalidPath, Message: err.Error()}
	} else if !info.IsDir() {
		return registry.Project{}, &ipc.Error{Code: CodeInvalidPath, Message: fmt.Sprintf("path %q is not a directory", path)}
	}
	proj := registry.Project{Name: name, Path: path}
	if info, err := os.Stat(filepath.Join(path, ".adjudicate.json")); err == nil && info.Mode().IsRegular() {
		proj.Adj = true
	}

	err := func() error {
		d.regMu.Lock()
		defer d.regMu.Unlock()
		f, err := d.loadRegistry()
		if err != nil {
			return err
		}
		if _, dup := find(f, name); dup {
			return &ipc.Error{Code: CodeDuplicateName, Message: fmt.Sprintf("a project named %q is already registered", name)}
		}
		f.Projects = append(f.Projects, proj)
		if err := registry.Save(d.registryPath(), f); err != nil {
			return &ipc.Error{Code: CodeRegistry, Message: err.Error()}
		}
		return nil
	}()
	if err != nil {
		return registry.Project{}, err
	}
	// S1647 (*proposed*): configure the slicer merge drivers the project names.
	// The project is added either way: a failure stays silent here, and ork
	// doctor and the run plan still name the drivers that are missing.
	_ = engine.ConfigureMergeDrivers(ctx, d.runDeps(proj).Slicer.Bin, d.runs.deps.GitBin, proj.Path)
	return proj, nil
}

func (d *Daemon) removeProject(name string) error {
	d.runs.specStateMu.Lock()
	defer d.runs.specStateMu.Unlock()
	d.regMu.Lock()
	defer d.regMu.Unlock()
	f, err := d.loadRegistry()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(f.Projects, func(p registry.Project) bool { return p.Name == name })
	if i < 0 {
		return notFound(name, f)
	}
	// Hold runs.mu through Save; the check sees starts that took it first.
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	ids, err := d.unfinishedRunsLocked(name)
	if err != nil {
		return ipc.ErrorOf(err)
	}
	if len(ids) != 0 {
		return &ipc.Error{Code: CodeProjectBusy, Message: fmt.Sprintf("project %s has unfinished runs: %s", name, strings.Join(ids, ", "))}
	}
	f.Projects = slices.Delete(f.Projects, i, i+1)
	if err := registry.Save(d.registryPath(), f); err != nil {
		return &ipc.Error{Code: CodeRegistry, Message: err.Error()}
	}
	d.cache.Forget(name)
	// The project is gone: so are its saved waves (S215, NW-Q6, owner
	// 2026-11-07), as are its spec check records. Both run; the first error is
	// returned.
	wavesErr := d.dropSavedWaves(name)
	if err := d.removeProjectSpecsLocked(name); err != nil {
		return err
	}
	return wavesErr
}

// feedbackForSlugs checks the tool names of a feedback_for setting and returns
// their slugs, deduplicated, in order; nil for an empty list (S1763, *proposed*).
// A name is trimmed, must not be empty, and must hold no comma, bar, space or
// control character.
func feedbackForSlugs(names []string) ([]string, error) {
	var slugs []string
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			return nil, fmt.Errorf("feedback_for: a tool name must not be blank")
		}
		if strings.ContainsFunc(name, func(r rune) bool { return r == ',' || r == '|' || r == ' ' || unicode.IsControl(r) }) {
			return nil, fmt.Errorf("feedback_for: tool name %q must not hold a comma, bar, space or control character", name)
		}
		if slug := engine.ToolFeedbackSlug(name); !slices.Contains(slugs, slug) {
			slugs = append(slugs, slug)
		}
	}
	return slugs, nil
}

// setProject changes the optional registry fields p sets (S161, *proposed*).
// It validates every value before it takes regMu, and saves the registry once.
// While the project has unfinished runs it refuses a call that sets a field a
// running slice reads, and allows the cap, the budgets, the patterns, the
// bell (S265, S224, *proposed*) and feedback_for (S1763; adj 1146, decided).
func (d *Daemon) setProject(ctx context.Context, p SetProjectParams) (SetProjectResult, error) {
	var result SetProjectResult
	proj, err := d.updateProject(ctx, p, &result)
	result.Project = proj.WithMaskedVendorEnv() // the saved registry keeps the values (S192, adj 701)
	return result, err
}

func (d *Daemon) updateProject(ctx context.Context, p SetProjectParams, result *SetProjectResult) (registry.Project, error) {
	bad := func(format string, args ...any) error {
		return &ipc.Error{Code: CodeBadParams, Message: fmt.Sprintf(format, args...)}
	}
	if p.Name == "" {
		return registry.Project{}, bad("projects.set needs a project name")
	}
	if p.SetsNothing() {
		return registry.Project{}, bad("projects.set sets no field")
	}
	if p.UIPassSkills != nil {
		if err := registry.ValidateUIPassSkills(*p.UIPassSkills); err != nil {
			return registry.Project{}, bad("%v", err)
		}
	}
	if p.ReviewerScripts != nil {
		if err := registry.ValidateReviewerScripts(*p.ReviewerScripts); err != nil {
			return registry.Project{}, bad("%v", err)
		}
	}
	var feedbackFor []string
	if p.FeedbackFor != nil {
		var err error
		if feedbackFor, err = feedbackForSlugs(*p.FeedbackFor); err != nil {
			return registry.Project{}, bad("%v", err)
		}
	}
	if p.SpecCheckRows != nil {
		if err := registry.ValidateSpecCheckRows(*p.SpecCheckRows); err != nil {
			return registry.Project{}, bad("%v", err)
		}
	}
	if p.UIPassRows != nil {
		if err := registry.ValidateUIPassRows(*p.UIPassRows); err != nil {
			return registry.Project{}, bad("%v", err)
		}
	}
	if p.UIDoc != nil {
		if err := registry.ValidateUIDoc(*p.UIDoc); err != nil {
			return registry.Project{}, bad("%v", err)
		}
	}
	if p.LocalTrial != nil && *p.LocalTrial != "" {
		if _, err := registry.ParseLocalTrial(*p.LocalTrial); err != nil {
			return registry.Project{}, bad("%v", err)
		}
	}
	if p.HelpCommand != nil {
		if err := registry.ValidateHelpCommand(*p.HelpCommand); err != nil {
			return registry.Project{}, bad("%v", err)
		}
	}
	if p.ReportArtifact != nil {
		// S1589; adj 1072: trimmed, as settings.set trims dashboard_artifact.
		artifact := strings.TrimSpace(*p.ReportArtifact)
		if err := registry.ValidateArtifactSlug(artifact); err != nil {
			return registry.Project{}, bad("report_artifact: %v", err)
		}
		p.ReportArtifact = &artifact
	}
	if p.WorktreePattern != nil {
		if err := registry.ValidatePattern("worktree_pattern", *p.WorktreePattern); err != nil {
			return registry.Project{}, bad("%v", err)
		}
	}
	if p.BranchPattern != nil {
		if err := registry.ValidatePattern("branch_pattern", *p.BranchPattern); err != nil {
			return registry.Project{}, bad("%v", err)
		}
	}
	for _, n := range []struct {
		name string
		v    *int
	}{{"check_minutes", p.CheckMinutes}, {"cap", p.Cap}, {"budget_minutes", p.BudgetMinutes}, {"budget_tokens", p.BudgetTokens}, {"spec_ahead_buffer", p.SpecAheadBuffer}} {
		if n.v != nil && *n.v < 0 {
			return registry.Project{}, bad("%s must not be negative, got %d", n.name, *n.v)
		}
	}

	if err := validateProjectExtras(p); err != nil {
		return registry.Project{}, err
	}
	// The daemon's own rebuild is only for a self-host project (S431, *proposed*;
	// adj 464). The read runs git, so it is before the locks below.
	if p.AutoRebuild != nil && *p.AutoRebuild {
		f0, err := d.loadRegistry()
		if err != nil {
			return registry.Project{}, err
		}
		cur, ok := find(f0, p.Name)
		if !ok {
			return registry.Project{}, notFound(p.Name, f0)
		}
		if selfHost, _ := d.projectBuild(ctx, cur); !selfHost {
			return registry.Project{}, bad("auto_rebuild is only for a self-host project: the daemon's build is not a commit of %s", cur.Path)
		}
	}

	d.regMu.Lock()
	defer d.regMu.Unlock()
	f, err := d.loadRegistry()
	if err != nil {
		return registry.Project{}, err
	}
	i := slices.IndexFunc(f.Projects, func(q registry.Project) bool { return q.Name == p.Name })
	if i < 0 {
		return registry.Project{}, notFound(p.Name, f)
	}
	// Hold runs.mu through Save, as removeProject does. startRun admits a run
	// under the same lock, so a start sees either the old entry before the
	// check above or the new one after Save. A start whose plan read the old
	// entry and that admits after Save refuses with "plan changed".
	d.runs.mu.Lock()
	defer d.runs.mu.Unlock()
	ids, err := d.unfinishedRunsLocked(p.Name)
	if err != nil {
		return registry.Project{}, ipc.ErrorOf(err)
	}
	if refused := p.fieldsReadByARun(); len(ids) != 0 && len(refused) != 0 {
		return registry.Project{}, &ipc.Error{Code: CodeProjectBusy, Message: busyMessage(p.Name, ids, refused)}
	}
	// S1763 (*proposed*): a tool's feedback goes to one project, so a slug that
	// another registered project already claims is refused.
	for _, slug := range feedbackFor {
		for j, other := range f.Projects {
			if j != i && slices.Contains(other.FeedbackFor, slug) {
				return registry.Project{}, bad("feedback_for: the tool %q is already claimed by project %s", slug, other.Name)
			}
		}
	}
	proj := &f.Projects[i]
	// S248 (*proposed*): a dry run works on a copy and never saves, so the
	// registry entry and the file stay where they are.
	if p.DryRun {
		c := *proj
		proj = &c
	}
	if p.NotifyCommand != nil {
		proj.NotifyCommand = *p.NotifyCommand
	}
	// The preset and allow_add read the check command this call saves.
	base := *proj
	if p.CheckCommand != nil {
		base.CheckCommand = *p.CheckCommand
	}
	// S285 (*proposed*): a round check command needs a check command, so the
	// check before the gate and the landing re-check always run a real one. The
	// rule holds for what the registry would hold after this call.
	if p.RoundCheckCommand != nil {
		base.RoundCheckCommand = *p.RoundCheckCommand
	}
	if base.RoundCheckCommand != "" && base.CheckCommand == "" {
		return registry.Project{}, bad("round_check_command needs a check_command: the check before the gate and the landing re-check run it; set --check with --round-check, or clear --round-check")
	}
	// S431 (*proposed*): auto_rebuild needs a build command, as the registry would
	// hold it after this call.
	rebuilds, buildCommand := proj.AutoRebuild, proj.BuildCommand
	if p.AutoRebuild != nil {
		rebuilds = *p.AutoRebuild
	}
	if p.BuildCommand != nil {
		buildCommand = *p.BuildCommand
	}
	if rebuilds && buildCommand == "" {
		return registry.Project{}, bad("auto_rebuild needs a build_command: the daemon runs it to rebuild; set --build with --auto-rebuild on, or set --auto-rebuild off")
	}
	if !p.NoVerify {
		if refusal := verifyNewCheck(ctx, *proj, p); refusal != "" {
			return registry.Project{}, bad("%s", refusal)
		}
	}
	withExtras, err := withProjectExtras(base, p)
	if err != nil {
		return registry.Project{}, err
	}
	if len(p.AllowAdd) > 0 {
		// Resolve the list before additions, including a preset in this call.
		before, err := withProjectExtras(base, SetProjectParams{Preset: p.Preset})
		if err != nil {
			return registry.Project{}, err
		}
		result.Added, result.AlreadyListed = map[string][]string{}, map[string][]string{}
		for role, patterns := range p.AllowAdd {
			perm, err := engine.ResolvePermission(before, role)
			if err != nil {
				return registry.Project{}, err
			}
			listed := slices.Clone(perm.Allow)
			for _, pattern := range patterns {
				if slices.Contains(listed, pattern) {
					result.AlreadyListed[role] = append(result.AlreadyListed[role], pattern)
				} else {
					result.Added[role] = append(result.Added[role], pattern)
					listed = append(listed, pattern)
				}
			}
		}
	}
	proj.EnvironmentLines, proj.Permissions, proj.VendorEnv = withExtras.EnvironmentLines, withExtras.Permissions, withExtras.VendorEnv
	if p.HelpCommand != nil {
		proj.HelpCommand = *p.HelpCommand
	}
	if p.ReportArtifact != nil {
		proj.ReportArtifact = *p.ReportArtifact
	}
	if p.RefBundle != nil {
		// S1420; adj 1014: a clone, nil when empty, so the file holds no `[]`.
		proj.RefBundle = slices.Clone(*p.RefBundle)
		if len(proj.RefBundle) == 0 {
			proj.RefBundle = nil
		}
	}
	if p.Push != nil {
		proj.Push = *p.Push
	}
	if p.WakeCommit != nil {
		proj.WakeCommit = *p.WakeCommit
	}
	if p.FileLater != nil {
		proj.FileLater = *p.FileLater
	}
	if p.WakeRefile != nil {
		proj.WakeRefile = *p.WakeRefile
	}
	if p.Bell != nil {
		bell := *p.Bell
		proj.Bell = &bell
	}
	if p.Muted != nil {
		proj.Muted = *p.Muted
	}
	if p.AutoLand != nil {
		autoLand := *p.AutoLand
		proj.AutoLand = &autoLand
	}
	if p.AutoAnswer != nil {
		proj.AutoAnswer = *p.AutoAnswer // S1899; adj 1270
	}
	if p.AutoAnswerRoutine != nil {
		proj.AutoAnswerRoutine = *p.AutoAnswerRoutine // S2142; adj 1410
	}
	if p.UIPassSkills != nil {
		proj.UIPassSkills = append([]string(nil), (*p.UIPassSkills)...)
	}
	if p.ReviewerScripts != nil {
		proj.ReviewerScripts = append([]string(nil), (*p.ReviewerScripts)...)
	}
	if p.FeedbackFor != nil {
		proj.FeedbackFor = feedbackFor // nil when empty, so the file holds no `[]`
	}
	if p.SpecCheckRows != nil {
		proj.SpecCheckRows = append([]string(nil), (*p.SpecCheckRows)...)
	}
	if p.UIPassRows != nil {
		proj.UIPassRows = append([]string(nil), (*p.UIPassRows)...)
	}
	if p.UIDoc != nil {
		proj.UIDoc = *p.UIDoc
		if proj.UIDoc != "" {
			proj.UIDoc = filepath.Clean(proj.UIDoc)
		}
	}
	if p.WorktreePattern != nil {
		proj.WorktreePattern = *p.WorktreePattern
	}
	if p.BranchPattern != nil {
		proj.BranchPattern = *p.BranchPattern
	}
	if p.CheckCommand != nil {
		proj.CheckCommand = *p.CheckCommand
	}
	if p.BuildCommand != nil {
		proj.BuildCommand = *p.BuildCommand
	}
	if p.ContractProbe != nil {
		proj.ContractProbe = *p.ContractProbe
	}
	if p.SlicerCheckCommand != nil {
		proj.SlicerCheckCommand = *p.SlicerCheckCommand
	}
	if p.AutoRebuild != nil {
		proj.AutoRebuild = *p.AutoRebuild
	}
	if p.RoundCheckCommand != nil {
		proj.RoundCheckCommand = *p.RoundCheckCommand
	}
	if p.CheckCommand != nil || p.RoundCheckCommand != nil {
		// S295 (*proposed*; owner decision 2026-11-10): --no-verify is
		// remembered with the commands it stored, and a change of either
		// command without it clears it.
		proj.NoVerifyCheck = p.NoVerify
	}
	if p.CheckMinutes != nil {
		proj.CheckMinutes = *p.CheckMinutes
	}
	if p.Cap != nil {
		proj.Cap = *p.Cap
	}
	if p.BudgetMinutes != nil {
		proj.Budgets.Minutes = *p.BudgetMinutes
	}
	if p.BudgetTokens != nil {
		proj.Budgets.Tokens = *p.BudgetTokens
	}
	if p.SpecAheadBuffer != nil {
		proj.SpecAheadBuffer = *p.SpecAheadBuffer
	}
	if p.LocalTrial != nil {
		if *p.LocalTrial == "" {
			proj.LocalTrial = nil
		} else if trial, err := registry.ParseLocalTrial(*p.LocalTrial); err == nil {
			trial.SetAt = d.cfg.Clock.Now()
			proj.LocalTrial = &trial
		}
	}
	if !p.DryRun {
		if err := registry.Save(d.registryPath(), f); err != nil {
			return registry.Project{}, &ipc.Error{Code: CodeRegistry, Message: err.Error()}
		}
		if p.Cap != nil {
			// A raised cap is read at the next admission; start the queued runs
			// that now fit, as settings.set does (S265, *proposed*). A lowered
			// cap stops nothing.
			d.runs.lastRegistry = f
			d.startQueuedLocked(f)
		}
		if p.AutoRebuild != nil && *p.AutoRebuild {
			d.rebuild.bg.Go(d.checkRebuild) // a daemon already behind main starts its drain now (S431)
		}
	}
	return *proj, nil
}

// verifyNewCheck is the static check (S295, *proposed*) of the check command
// and the round check command that p sets and that are not empty. It returns the
// refusal, or "" when they can run. The round check runs in the project's own
// folder of the worktree (S293), and the main checkout's equivalent of that
// folder is the project's path, not the top of its repository. A project path
// that is not a directory is left to ork doctor.
func verifyNewCheck(ctx context.Context, proj registry.Project, p SetProjectParams) string {
	if info, err := os.Stat(proj.Path); err != nil || !info.IsDir() {
		return ""
	}
	var problems []string
	for _, command := range []*string{p.CheckCommand, p.RoundCheckCommand} {
		if command != nil && *command != "" {
			problems = append(problems, engine.VerifyCheckIn(ctx, proj.Path, *command, engine.CheckDirLabel)...)
		}
	}
	if len(problems) == 0 {
		return ""
	}
	return fmt.Sprintf(engine.CheckCannotRunPrefix+"%s: %s; fix it, or store it anyway with --no-verify", proj.Path, strings.Join(problems, "; "))
}

// stateOf is one part's age and state, for a status.
func stateOf[T any](r source.Result[T], now time.Time) PartState {
	var st PartState
	if !r.ReadAt.IsZero() {
		st.AgeMs = now.Sub(r.ReadAt).Milliseconds()
	}
	st.Stale = r.Stale()
	if r.Err != nil {
		st.Error = ipc.ErrorOf(r.Err)
	}
	return st
}

// refresh reads every part of a project now, and returns once they are read.
func (d *Daemon) refresh(ctx context.Context, p RefreshParams) (any, error) {
	f, err := d.loadRegistry()
	if err != nil {
		return nil, err
	}
	proj, ok := find(f, p.Project)
	if !ok {
		return nil, notFound(p.Project, f)
	}
	return nil, d.cache.Refresh(ctx, proj, allParts...)
}

// busyMessage is the project_busy refusal of a projects.set call that sets
// fields a running slice reads (S265, *proposed*). It names the command line
// flags, since the command line is where the owner fixes the call.
func busyMessage(project string, runs, flags []string) string {
	list := strings.Join(flags, ", ")
	if n := len(flags); n > 1 {
		list = strings.Join(flags[:n-1], ", ") + " and " + flags[n-1]
	}
	pronoun := "it"
	if len(flags) > 1 {
		pronoun = "them"
	}
	return fmt.Sprintf("project %s has unfinished runs: %s; a running slice reads %s, so set %s after they finish or stop (--cap, --bell, the budgets and the worktree and branch patterns may change now)",
		project, strings.Join(runs, ", "), list, pronoun)
}
