// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
	"github.com/squalor-xyz/ork/internal/source"
)

// Client is a connection to the daemon. Snapshot makes it a source.Source,
// which S13 hands to the TUI.
type Client struct {
	c      *ipc.Client
	socket string
}

var _ source.Source = (*Client)(nil)

// Dial connects to the daemon's socket.
func Dial(ctx context.Context, socket string) (*Client, error) {
	c, err := ipc.Dial(ctx, socket)
	if err != nil {
		return nil, err
	}
	return &Client{c: c, socket: socket}, nil
}

// Close closes the connection.
func (c *Client) Close() error { return c.c.Close() }

// Status asks for the status of one project, or of all when project is empty.
func (c *Client) Status(ctx context.Context, project string) (*StatusResult, error) {
	var out StatusResult
	if err := c.c.Call(ctx, MethodStatus, StatusParams{Project: project}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Projects lists the registered projects.
func (c *Client) Projects(ctx context.Context) ([]registry.Project, error) {
	var out ProjectsResult
	if err := c.c.Call(ctx, MethodProjectsList, nil, &out); err != nil {
		return nil, err
	}
	return out.Projects, nil
}

// AddProject registers a project. An empty name means the base name of path.
func (c *Client) AddProject(ctx context.Context, path, name string) (registry.Project, error) {
	var out registry.Project
	err := c.c.Call(ctx, MethodProjectsAdd, AddProjectParams{Path: path, Name: name}, &out)
	return out, err
}

// RemoveProject unregisters a project.
func (c *Client) RemoveProject(ctx context.Context, name string) error {
	return c.c.Call(ctx, MethodProjectsRm, RemoveProjectParams{Name: name}, nil)
}

// SetProject changes the optional registry fields p sets and returns the
// project and allow_add changes (S161, S307, *proposed*).
func (c *Client) SetProject(ctx context.Context, p SetProjectParams) (SetProjectResult, error) {
	var out SetProjectResult
	err := c.c.Call(ctx, MethodProjectsSet, p, &out)
	return out, err
}

// ProjectSetup previews or runs one setup step through the owning tool.
func (c *Client) ProjectSetup(ctx context.Context, p ProjectSetupParams) (*ProjectSetupResult, error) {
	var out ProjectSetupResult
	if err := c.Call(ctx, MethodProjectSetup, p, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// SetSettings changes the file-level registry settings p sets and returns
// them as saved (S174, *proposed*).
func (c *Client) SetSettings(ctx context.Context, p SetSettingsParams) (SettingsResult, error) {
	var out SettingsResult
	err := c.c.Call(ctx, MethodSettingsSet, p, &out)
	return out, err
}

// Vendors lists the vendors the daemon remembers as out (S169, *proposed*).
func (c *Client) Vendors(ctx context.Context) (VendorsResult, error) {
	var out VendorsResult
	err := c.c.Call(ctx, MethodVendorsList, nil, &out)
	return out, err
}

// SetVendor marks a vendor out, or back, and returns the vendors that are out
// then (S169, *proposed*).
func (c *Client) SetVendor(ctx context.Context, p SetVendorParams) (VendorsResult, error) {
	var out VendorsResult
	err := c.c.Call(ctx, MethodVendorsSet, p, &out)
	return out, err
}

// Settings returns the file-level registry settings (S174, *proposed*).
func (c *Client) Settings(ctx context.Context) (SettingsResult, error) {
	var out SettingsResult
	err := c.c.Call(ctx, MethodSettingsGet, nil, &out)
	return out, err
}

// AutoSet puts a project on the autopilot allowlist or takes it off and returns
// its switch (S1594, *proposed*).
func (c *Client) AutoSet(ctx context.Context, p AutoSetParams) (AutoProject, error) {
	var out AutoProject
	err := c.c.Call(ctx, MethodAutoSet, p, &out)
	return out, err
}

// AutoStatus returns each project's switch and last pass (S1594, *proposed*).
func (c *Client) AutoStatus(ctx context.Context) (AutoStatusResult, error) {
	var out AutoStatusResult
	err := c.c.Call(ctx, MethodAutoStatus, nil, &out)
	return out, err
}

// AutoPass runs one autopilot pass now and returns the status after it (S1646,
// *proposed*; adj 1111).
func (c *Client) AutoPass(ctx context.Context, p AutoPassParams) (AutoStatusResult, error) {
	var out AutoStatusResult
	err := c.c.Call(ctx, MethodAutoPass, p, &out)
	return out, err
}

// Snapshot implements source.Source over the socket. The daemon looks the
// project up by p.Name. A failed call gives a snapshot whose every part holds
// the error, as an *ipc.Error with the tool's code when there was one.
func (c *Client) Snapshot(ctx context.Context, p registry.Project) source.Snapshot {
	var out SnapshotResult
	if err := c.c.Call(ctx, MethodSnapshot, SnapshotParams{Project: p.Name}, &out); err != nil {
		return source.Snapshot{
			Project:   p,
			Items:     source.Result[[]slicercli.Item]{Err: err},
			Deps:      source.Result[[]slicercli.Item]{Err: err},
			Goals:     source.Result[*slicercli.Goals]{Err: err},
			Runs:      source.Result[[]slicercli.RelayRun]{Err: err},
			BoardRuns: source.Result[[]slicercli.RelayRun]{Err: err},
			Open:      source.Result[[]adjcli.Record]{Err: err},
			Decided:   source.Result[[]adjcli.Record]{Err: err},
		}
	}
	return source.Snapshot{
		DaemonBuild:     out.DaemonBuild,
		SelfHost:        out.SelfHost,
		BehindMain:      out.BehindMain,
		Rebuild:         out.Rebuild,
		RolesRunning:    out.RolesRunning,
		VendorsOut:      out.VendorsOut,
		Unavailable:     out.Unavailable,
		Project:         out.Project,
		EngineRuns:      out.EngineRuns,
		EngineRunsError: out.EngineRunsError,
		Items:           out.Items.result(),
		Deps:            out.Deps.result(),
		Goals:           out.Goals.result(),
		Runs:            out.Runs.result(),
		BoardRuns:       out.BoardRuns.result(),
		Open:            out.Open.result(),
		Decided:         out.Decided.result(),
	}
}

// Subscribe makes focus the projects this connection shows. The daemon then
// sends this connection a notice for each change; read them with Next. Send
// requests on another connection.
func (c *Client) Subscribe(ctx context.Context, focus []string) error {
	return c.c.Call(ctx, MethodSubscribe, SubscribeParams{Focus: focus}, nil)
}

// Refresh reads every part of a project now and returns once they are read.
func (c *Client) Refresh(ctx context.Context, project string) error {
	return c.c.Call(ctx, MethodRefresh, RefreshParams{Project: project}, nil)
}

// Next waits for the next change notice on a subscribed connection.
func (c *Client) Next(ctx context.Context) (SnapshotChanged, error) {
	n, err := c.c.Next(ctx)
	if err != nil {
		return SnapshotChanged{}, err
	}
	var out SnapshotChanged
	if n.Method != MethodSnapshotChanged {
		return out, &ipc.Error{Code: "unexpected_notice", Message: "notice " + n.Method}
	}
	if err := json.Unmarshal(n.Params, &out); err != nil {
		return out, err
	}
	return out, nil
}

// Call sends an engine command over the daemon connection.
func (c *Client) Call(ctx context.Context, method string, params, result any) error {
	return c.c.Call(ctx, method, params, result)
}

// Approve approves the run's checked result without a confirmation round trip.
func (c *Client) Approve(ctx context.Context, run string) error {
	_, err := c.ApproveRecord(ctx, run)
	return err
}

// ApproveRecord approves the run and returns the run record the reply carries
// once the run rests again. It shows whether the slice landed or the landing
// went to a fix round (S148).
func (c *Client) ApproveRecord(ctx context.Context, run string) (runrec.Record, error) {
	var reply RunReply
	err := c.Call(ctx, MethodRunApprove, RunAction{Run: run}, &reply)
	return reply.Record, err
}

// WaveApprove approves each run of the wave that awaits approval, in start
// order, and returns once the loop has ended: every run of the wave with what
// the call did to it. It stops at the first run that does not land, and it is
// refused, approving nothing, while a human check is open (S222, *proposed*).
func (c *Client) WaveApprove(ctx context.Context, wave string) (WaveApproveResult, error) {
	var result WaveApproveResult
	err := c.Call(ctx, MethodWaveApprove, WaveAction{Wave: wave}, &result)
	return result, err
}

// Fix sends the owner's note to a fix round of the run that awaits approval.
// The call returns when the run rests again.
func (c *Client) Fix(ctx context.Context, run, note string) error {
	return c.Call(ctx, MethodRunFix, RunAction{Run: run, Text: note}, nil)
}

// MarkCheck ticks the run's n-th (one-based) human check, marks it "later", or
// reopens it with an empty state.
func (c *Client) MarkCheck(ctx context.Context, run string, n int, state string) error {
	return c.Call(ctx, MethodRunCheck, RunAction{Run: run, Check: n, State: state}, nil)
}

// Render reads the text of one render of the run, by the name its card lists
// (run.render, S121, *proposed*).
func (c *Client) Render(ctx context.Context, run, name string) (string, error) {
	var reply RenderReply
	err := c.Call(ctx, MethodRunRender, RunAction{Run: run, Name: name}, &reply)
	return reply.Text, err
}

// LandCheck reads the current advisory check for a run awaiting approval.
func (c *Client) LandCheck(ctx context.Context, run string) (engine.LandCheck, error) {
	var result engine.LandCheck
	err := c.Call(ctx, MethodRunLandCheck, RunAction{Run: run}, &result)
	return result, err
}

// Report reads one role report by its stored name (proposed, S176).
func (c *Client) Report(ctx context.Context, run, name string) (string, error) {
	var reply ReportReply
	err := c.Call(ctx, MethodRunReport, RunAction{Run: run, Name: name}, &reply)
	return reply.Text, err
}

// Show reads what the stored record says of a run (run.show, S297, *proposed*).
func (c *Client) Show(ctx context.Context, run string) (ShowReply, error) {
	var reply ShowReply
	err := c.Call(ctx, MethodRunShow, RunAction{Run: run}, &reply)
	return reply, err
}

// Stop stops an engine run after the caller has confirmed it.
func (c *Client) Stop(ctx context.Context, run string) error {
	return c.Call(ctx, MethodRunStop, RunAction{Run: run}, nil)
}

// EndLedger ends a stale slicer ledger run of a registered project after the
// caller has confirmed it (run.end-ledger, S175, *proposed*).
func (c *Client) EndLedger(ctx context.Context, project, run string) error {
	return c.Call(ctx, MethodRunEndLedger, RunAction{Project: project, Run: run}, nil)
}

// Retry retries a paused run after the caller has confirmed it. It sends no
// no_wait, so the call waits until the run rests (S237).
func (c *Client) Retry(ctx context.Context, run string) error {
	_, err := c.RetryAction(ctx, run)
	return err
}

// RetryAction is Retry that returns the reply's notice: "resume waits for a
// slot; ..." when the caps leave no room for the run to start (S274, *proposed*).
func (c *Client) RetryAction(ctx context.Context, run string) (string, error) {
	var reply RunReply
	err := c.Call(ctx, MethodRunRetry, RunAction{Run: run}, &reply)
	return reply.Message, err
}

// Answer resumes a paused question with the owner's text.
func (c *Client) Answer(ctx context.Context, run, text string) error {
	_, err := c.AnswerAction(ctx, RunAction{Run: run, Text: text})
	return err
}

// WaveSuggest reads slicer's plan-parallel waves for a registered project.
func (c *Client) WaveSuggest(ctx context.Context, project string) (*slicercli.ParallelPlan, error) {
	var out slicercli.ParallelPlan
	if err := c.Call(ctx, MethodWaveSuggest, WaveSuggestParams{Project: project}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// WaveOverlap reads the paths that the items share. Items needs at least two.
func (c *Client) WaveOverlap(ctx context.Context, project string, items []string) (*slicercli.Overlap, error) {
	var out slicercli.Overlap
	if err := c.Call(ctx, MethodWaveOverlap, WaveOverlapParams{Project: project, Items: items}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// MatrixApply validates or applies a slicer matrix change set.
func (c *Client) MatrixApply(ctx context.Context, p MatrixApplyParams) (*MatrixApplyResult, error) {
	var out MatrixApplyResult
	if err := c.Call(ctx, MethodMatrixApply, p, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// MatrixCopy previews (p.DryRun) or runs a copy of one registered project's
// role matrix to others (S261, *proposed*). A project's refusal is in the
// result; a bad request or an unreadable source is the error.
func (c *Client) MatrixCopy(ctx context.Context, p MatrixCopyParams) (*MatrixCopyResult, error) {
	var out MatrixCopyResult
	if err := c.Call(ctx, MethodMatrixCopy, p, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RolesMatrix reads the registered project's role matrix with ork's reading
// of each row.
func (c *Client) RolesMatrix(ctx context.Context, project string) (*RolesMatrixResult, error) {
	var out RolesMatrixResult
	if err := c.Call(ctx, MethodRolesMatrix, RolesMatrixParams{Project: project}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ProjectsShow reads every setting of one project, from ork, slicer and adj
// (S247, *proposed*). A part that slicer could not read is in the result's
// Slicer.Errors; only an unknown project or a registry fault is an error.
func (c *Client) ProjectsShow(ctx context.Context, name string) (*ProjectsShowResult, error) {
	var out ProjectsShowResult
	if err := c.Call(ctx, MethodProjectsShow, ProjectsShowParams{Name: name}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// MatrixEdit previews (p.Preview) or runs one relay-roles write in the
// registered project (S173, *proposed*). Slicer's refusal comes back as the
// error it sent.
func (c *Client) MatrixEdit(ctx context.Context, p MatrixEditParams) (*MatrixEditResult, error) {
	var out MatrixEditResult
	if err := c.Call(ctx, MethodMatrixEdit, p, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ItemShow reads the registered project's item detail.
func (c *Client) ItemShow(ctx context.Context, project, id string) (*slicercli.Detail, error) {
	var out ItemShowResult
	if err := c.Call(ctx, MethodItemShow, ItemShowParams{Project: project, ID: id}, &out); err != nil {
		return nil, err
	}
	return out.Detail, nil
}

// ItemNote adds a note through slicer and refreshes the project's items.
func (c *Client) ItemNote(ctx context.Context, project, item, text string) error {
	var out ItemNoteResult
	return c.Call(ctx, MethodItemNote, ItemNoteParams{Project: project, Item: item, Text: text}, &out)
}

// Plan resolves the slice's launch plan without starting it.
func (c *Client) Plan(ctx context.Context, params RunParams) (*RunPlan, error) {
	var out RunPlan
	if err := c.Call(ctx, MethodRunPlan, params, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Start starts the slice with its confirmed plan.
func (c *Client) Start(ctx context.Context, params RunParams) (runrec.Record, error) {
	var out runrec.Record
	err := c.Call(ctx, MethodRunStart, params, &out)
	return out, err
}

// WaveStart starts the items with their confirmed plans.
func (c *Client) WaveStart(ctx context.Context, params WaveStartParams) (*WaveResult, error) {
	var out WaveResult
	if err := c.Call(ctx, MethodWaveStart, params, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// WaveDefine saves a wave under a name (S215, *proposed*).
func (c *Client) WaveDefine(ctx context.Context, params WaveDefineParams) (*SavedWave, error) {
	var out SavedWave
	if err := c.Call(ctx, MethodWaveDefine, params, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// WaveList lists the saved waves of the project, or of every project when
// project is empty, with each member's status from slicer (S215, *proposed*).
func (c *Client) WaveList(ctx context.Context, project string) (*WaveListResult, error) {
	var out WaveListResult
	if err := c.Call(ctx, MethodWaveList, WaveListParams{Project: project}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// WaveRm removes a saved wave and returns it (S215, *proposed*).
func (c *Client) WaveRm(ctx context.Context, project, name string) (*SavedWave, error) {
	var out SavedWave
	if err := c.Call(ctx, MethodWaveRm, WaveRmParams{Project: project, Name: name}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// SpecCheck runs the spec check for the items, or returns the answers the
// daemon remembers for their current specs. Lineups are the owner's lineup
// overrides by item: a local implementer's item is carved into slivers by the
// check (S359, *proposed*), so the check must know the implementer.
func (c *Client) SpecCheck(ctx context.Context, project string, items []string, lineups map[string]map[string][]runrec.LineupEntry) (*SpecCheckResult, error) {
	var out SpecCheckResult
	if err := c.specCall(ctx, MethodSpecCheck, SpecCheckParams{Project: project, Items: items, Lineups: lineups}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// SpecPermission reads or answers a live tool permission without waiting for
// the running spec check's specMu lock or recording a spec decision.
func (c *Client) SpecPermission(ctx context.Context, p SpecPermissionParams) (*SpecPermissionResult, error) {
	var out SpecPermissionResult
	if err := c.Call(ctx, MethodSpecPermission, p, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// SpecAnswer records the owner's answers to an item's open spec questions.
func (c *Client) SpecAnswer(ctx context.Context, params SpecAnswerParams) (*SpecAnswerResult, error) {
	var out SpecAnswerResult
	if err := c.specCall(ctx, MethodSpecAnswer, params, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// SpecDraft drafts the item's spec sections with the spec-draft role and
// returns the proposal; it writes nothing (S179).
func (c *Client) SpecDraft(ctx context.Context, project, item string) (*SpecDraftResult, error) {
	var out SpecDraftResult
	if err := c.specCall(ctx, MethodSpecDraft, SpecDraftParams{Project: project, Item: item}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// SpecDraftApply replaces the sections of the item's draft that the owner
// approved (S179).
func (c *Client) SpecDraftApply(ctx context.Context, params SpecDraftApplyParams) (*SpecDraftApplyResult, error) {
	var out SpecDraftApplyResult
	if err := c.specCall(ctx, MethodSpecDraftApply, params, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Cleanup removes a merged run's worktree and branch after owner confirmation.
func (c *Client) Cleanup(ctx context.Context, run string) error {
	return c.Call(ctx, MethodRunCleanup, RunAction{Run: run}, nil)
}

// UnavailableProjects returns stored run groups without registering them.
func (c *Client) UnavailableProjects(ctx context.Context) ([]source.Snapshot, error) {
	var out ProjectsResult
	if err := c.c.Call(ctx, MethodProjectsList, nil, &out); err != nil {
		return nil, err
	}
	var groups []source.Snapshot
	for _, p := range out.Unavailable {
		groups = append(groups, source.Snapshot{Project: registry.Project{Name: p.Name}, Unavailable: true, EngineRuns: p.EngineRuns})
	}
	return groups, nil
}

// AnswerAction passes the TUI's optional adj filing request and returns its
// notice. The TUI sends no no_wait, so the call waits until the run rests (S237).
func (c *Client) AnswerAction(ctx context.Context, action RunAction) (string, error) {
	var reply RunReply
	err := c.Call(ctx, MethodRunAnswer, action, &reply)
	return reply.Message, err
}

// FileFinding files the run's later finding n (one-based) as a slice after the
// owner confirmed it, and returns the notice that names the new slice.
func (c *Client) FileFinding(ctx context.Context, run string, n int) (string, error) {
	var reply RunReply
	err := c.Call(ctx, MethodRunFile, RunAction{Run: run, Finding: n}, &reply)
	return reply.Message, err
}

// Spec jobs can wait for the role or specMu. A separate connection keeps
// snapshots and other sitting actions from queuing behind that wait.
func (c *Client) specCall(ctx context.Context, method string, params, result any) error {
	job, err := ipc.Dial(ctx, c.socket)
	if err != nil {
		return err
	}
	defer job.Close()
	return job.Call(ctx, method, params, result)
}

// ItemNew files a slice without a run.
func (c *Client) ItemNew(ctx context.Context, p ItemNewParams) (ItemNewResult, error) {
	var out ItemNewResult
	err := c.Call(ctx, MethodItemNew, p, &out)
	return out, err
}

// AdjAnswer records an owner answer and returns adj's notice.
func (c *Client) AdjAnswer(ctx context.Context, p AdjAnswerParams) (string, error) {
	var out AdjAnswerResult
	err := c.Call(ctx, MethodAdjAnswer, p, &out)
	return out.Message, err
}

// AdjAsk files an owner question and returns its id.
func (c *Client) AdjAsk(ctx context.Context, p AdjAskParams) (int, error) {
	var out AdjAskResult
	err := c.Call(ctx, MethodAdjAsk, p, &out)
	return out.ID, err
}

// RelayAnswer records an owner answer to an external relay question.
func (c *Client) RelayAnswer(ctx context.Context, p RelayAnswerParams) (string, error) {
	var out RelayAnswerResult
	err := c.Call(ctx, MethodRelayAnswer, p, &out)
	return out.Message, err
}

// ItemPark parks an item and refreshes the project's items and dependencies.
func (c *Client) ItemPark(ctx context.Context, project, item string) error {
	var out ItemParkResult
	return c.Call(ctx, MethodItemPark, ItemParkParams{Project: project, Item: item}, &out)
}

// ItemUnpark unparks an item and refreshes the project's items and dependencies.
func (c *Client) ItemUnpark(ctx context.Context, project, item string) error {
	var out ItemParkResult
	return c.Call(ctx, MethodItemUnpark, ItemParkParams{Project: project, Item: item}, &out)
}

// ItemMove saves a queue move and reports whether the displayed index changed.
func (c *Client) ItemMove(ctx context.Context, project, item, other, position string) (bool, error) {
	var out ItemMoveResult
	err := c.Call(ctx, MethodItemMove, ItemMoveParams{Project: project, Item: item, Other: other, Position: position}, &out)
	return out.Changed, err
}
