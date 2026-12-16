// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os/exec"
	"strings"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

type waveTickReport struct {
	Projects []waveTickProject `json:"projects"`
}

type waveTickProject struct {
	Project          string              `json:"project"`
	Landable         []waveTickRun       `json:"landable"`
	Slots            waveTickSlots       `json:"slots"`
	Ready            waveTickReady       `json:"ready"`
	DaemonBehindMain bool                `json:"daemon_behind_main"`
	RolesRunning     bool                `json:"roles_running"`
	CI               waveTickCI          `json:"ci"`
	ToolFeedback     []daemon.OpenRecord `json:"tool_feedback"`
	OwnerQuestions   waveTickQuestions   `json:"owner_questions"`
	OwnerHold        bool                `json:"owner_hold,omitempty"`
	Next             []waveTickAction    `json:"next"`
}

type waveTickRun struct {
	ID   string `json:"id"`
	Item string `json:"item"`
}

type waveTickSlots struct {
	Running int `json:"running"`
	Cap     int `json:"cap"`
	Free    int `json:"free"`
	// Keep the daemon's cloud and local pool facts together with project slots.
	daemon.SlotUse
}

type waveTickReady struct {
	Count     int  `json:"count"`
	Threshold int  `json:"threshold"`
	Below     bool `json:"below"`
}

type waveTickCI struct {
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	SHA        string `json:"sha"`
	URL        string `json:"url"`
	Reason     string `json:"reason,omitempty"`
}

type waveTickQuestions struct {
	Adj       []daemon.OpenRecord    `json:"adj"`
	SpecCheck []daemon.SpecQuestions `json:"spec_check"`
}

type waveTickAction struct {
	Action  string `json:"action"`
	Reason  string `json:"reason"`
	Command string `json:"command"`
}

// waveTick only reads facts. In particular, it must not use call/session:
// their connection path may start a daemon or rebuild a stale daemon.
func (a *App) waveTick(ctx context.Context, o *output, args []string) int {
	fs := flag.NewFlagSet("wave tick", flag.ContinueOnError)
	buffer := fs.Int("buffer", 8, "spec-ahead threshold")
	fs.BoolVar(&o.json, "json", o.json, "print JSON")
	pos, err := parse(fs, args)
	if err != nil {
		return o.usage("wave tick: %v", err)
	}
	if len(pos) > 1 {
		return o.usage("wave tick takes at most one PROJECT")
	}
	if *buffer < 1 {
		return o.usage("wave tick: --buffer must be positive")
	}
	call := a.Call
	if call == nil {
		c, err := daemon.Dial(ctx, a.Socket)
		if err != nil {
			return o.fail(ExitFailure, codeDaemon, fmt.Sprintf("no daemon answers at %s: %v", a.Socket, dialCause(err)))
		}
		defer c.Close()
		call = c.Call
	}
	var projects daemon.ProjectsResult
	if err := call(ctx, daemon.MethodProjectsList, nil, &projects); err != nil {
		return o.failErr(err)
	}
	if len(pos) == 1 {
		selected := []registry.Project{}
		for _, p := range projects.Projects {
			if p.Name == pos[0] {
				selected = append(selected, p)
			}
		}
		if len(selected) == 0 {
			return o.fail(ExitFailure, daemon.CodeNotFound, fmt.Sprintf("no project named %q", pos[0]))
		}
		projects.Projects = selected
	}
	report := waveTickReport{Projects: []waveTickProject{}}
	if len(projects.Projects) > 0 {
		// Read all projects even for a named tick: behindMain and RolesRunning
		// describe the single daemon, including a self-host in another project.
		var status daemon.StatusResult
		if err := call(ctx, daemon.MethodStatus, daemon.StatusParams{}, &status); err != nil {
			return o.failErr(err)
		}
		for _, project := range projects.Projects {
			plan, err := (slicercli.Client{Bin: a.Tools.Slicer}).PlanParallel(ctx, project.Path)
			if err != nil {
				return o.failErr(err)
			}
			ready, _ := daemon.SpecAheadPick(plan, nil, 0)
			p := newWaveTickProject(project, status, ready, *buffer)
			p.CI = readWaveTickCI(ctx, project.Path)
			p.addNext()
			report.Projects = append(report.Projects, p)
		}
	}
	if o.json {
		return o.printJSON(report)
	}
	if len(report.Projects) == 0 {
		fmt.Fprintln(o.stdout, "no registered projects")
	}
	for i, p := range report.Projects {
		if i > 0 {
			fmt.Fprintln(o.stdout)
		}
		printWaveTick(o, p)
	}
	return ExitOK
}

func newWaveTickProject(project registry.Project, status daemon.StatusResult, ready, buffer int) waveTickProject {
	p := waveTickProject{
		Project: project.Name, Landable: []waveTickRun{}, ToolFeedback: []daemon.OpenRecord{},
		OwnerQuestions: waveTickQuestions{Adj: []daemon.OpenRecord{}, SpecCheck: []daemon.SpecQuestions{}},
		Next:           []waveTickAction{}, Ready: waveTickReady{Count: ready, Threshold: buffer, Below: ready < buffer},
		DaemonBehindMain: behindMain(status), RolesRunning: status.RolesRunning,
	}
	if status.Slots != nil {
		p.Slots.SlotUse = *status.Slots
	}
	p.Slots.Cap = project.Cap
	if p.Slots.Cap == 0 {
		// Owner policy (adj 1141): an unset project cap uses the cloud cap.
		p.Slots.Cap = p.Slots.CloudCap
	}
	for _, s := range status.Projects {
		if s.Name != project.Name {
			continue
		}
		p.OwnerHold = s.OwnerHold
		for _, r := range s.EngineRuns {
			if r.Dismissed || r.Unavailable || r.Superseded(s.EngineRuns) {
				continue
			}
			if r.State == runrec.StateAwaitingApproval && r.Card != nil && r.Card.Verdict == "PASS" {
				p.Landable = append(p.Landable, waveTickRun{ID: r.ID, Item: r.Item})
			}
			switch r.State {
			case runrec.StateSetup, runrec.StateImplement, runrec.StateChecks, runrec.StateReview,
				runrec.StateArchitect, runrec.StateGate, runrec.StateFinish, runrec.StateCommit, runrec.StateLand:
				p.Slots.Running++
			}
		}
		for _, rec := range s.Open {
			if strings.HasPrefix(rec.Key, "tool-feedback.") {
				p.ToolFeedback = append(p.ToolFeedback, rec)
			} else {
				p.OwnerQuestions.Adj = append(p.OwnerQuestions.Adj, rec)
			}
		}
		p.OwnerQuestions.SpecCheck = append(p.OwnerQuestions.SpecCheck, s.SpecQuestions...)
	}
	p.Slots.Free = max(0, p.Slots.Cap-p.Slots.Running)
	return p
}

const waveTickCICommand = "gh run list --branch main --limit 1 --json status,conclusion,headSha,url"

func readWaveTickCI(ctx context.Context, path string) waveTickCI {
	unavailable := func(reason string) waveTickCI { return waveTickCI{Status: "unavailable", Reason: reason} }
	gh, err := exec.LookPath("gh")
	if err != nil {
		return unavailable("gh is not on PATH")
	}
	cmd := exec.CommandContext(ctx, gh, "run", "list", "--branch", "main", "--limit", "1", "--json", "status,conclusion,headSha,url")
	cmd.Dir = path
	data, err := cmd.Output()
	if err != nil {
		return unavailable("gh run list failed: " + err.Error())
	}
	var runs []struct {
		Status, Conclusion, HeadSHA, URL string
	}
	if err := json.Unmarshal(data, &runs); err != nil {
		return unavailable("invalid gh run list response: " + err.Error())
	}
	if len(runs) == 0 {
		return unavailable("no main CI runs")
	}
	r := runs[0]
	return waveTickCI{Status: r.Status, Conclusion: r.Conclusion, SHA: r.HeadSHA, URL: r.URL}
}

func (p *waveTickProject) addNext() {
	add := func(action, reason, command string) {
		p.Next = append(p.Next, waveTickAction{Action: action, Reason: reason, Command: command})
	}
	project := waveTickArg(p.Project)
	inspect := "ork status --project " + project
	for _, r := range p.Landable {
		add("land", "gate passed for "+r.Item, "ork approve "+waveTickArg(r.ID))
	}
	// Unresolved asks get inspection commands, never a selected owner answer
	// (adj 1141). The fact records retain their options and recommendations.
	for _, q := range p.OwnerQuestions.Adj {
		// An autopilot project asks the owner only about a blocker (S1985).
		if !p.OwnerHold || q.Blocker {
			add("answer", fmt.Sprintf("open adj question #%d: %s", q.ID, q.Key), inspect)
		}
	}
	for _, q := range p.OwnerQuestions.SpecCheck {
		command := q.List
		if command == "" {
			command = "ork run " + project + " " + waveTickArg(q.Item) + " --questions"
		}
		if !p.OwnerHold || q.Blocker {
			add("answer", "open spec-check questions for "+q.Item, command)
		}
	}
	if p.Slots.Free > 0 && p.Ready.Count > 0 {
		add("refill", fmt.Sprintf("%d free project slots and %d ready slices", p.Slots.Free, p.Ready.Count), "ork wave start "+project+" --next")
	}
	if p.Ready.Below {
		add("spec-ahead", fmt.Sprintf("%d ready slices below threshold %d", p.Ready.Count, p.Ready.Threshold), fmt.Sprintf("ork wave spec-ahead %s --buffer %d", project, p.Ready.Threshold))
	}
	if p.DaemonBehindMain && !p.RolesRunning {
		add("rebuild-daemon", "daemon behind main and roles idle", "ork daemon restart --rebuild")
	}
	if p.CI.Status != "completed" || p.CI.Conclusion != "success" {
		add("check-ci", "latest main CI is not successful", waveTickCICommand)
	}
	for _, q := range p.ToolFeedback {
		add("file-feedback", fmt.Sprintf("open tool-feedback ask #%d: %s", q.ID, q.Key), inspect)
	}
}

// waveTickArg quotes one shell argument when the exact next command needs it.
func waveTickArg(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\r\n'\"`$;&|<>\\(){}[]*?!#~") && !strings.HasPrefix(s, "-") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}

// waveTickOwnerRows sorts an autopilot project's open questions into the blocker
// rows and the held rows of wave tick (S1985).
func waveTickOwnerRows(q waveTickQuestions) (blockers, held []string) {
	for _, r := range q.Adj {
		row := fmt.Sprintf("#%d %s: %s", r.ID, r.Key, r.Title)
		if r.Blocker {
			blockers = append(blockers, row)
		} else {
			held = append(held, row)
		}
	}
	for _, s := range q.SpecCheck {
		noun := "questions"
		if len(s.Keys) == 1 {
			noun = "question"
		}
		row := fmt.Sprintf("%s: %d %s (%s)", s.Item, len(s.Keys), noun, s.List)
		if s.Blocker {
			blockers = append(blockers, row)
		} else {
			held = append(held, row)
		}
	}
	return blockers, held
}

func printWaveTick(o *output, p waveTickProject) {
	fmt.Fprintf(o.stdout, "project: %s\n", p.Project)
	if len(p.Landable) == 0 {
		fmt.Fprintln(o.stdout, "landable: none")
	}
	for _, r := range p.Landable {
		fmt.Fprintf(o.stdout, "landable: %s %s\n", r.ID, r.Item)
	}
	s := p.Slots
	fmt.Fprintf(o.stdout, "slots: running %d cap %d free %d cloud %d/%d local %d/%d\n", s.Running, s.Cap, s.Free, s.CloudUsed, s.CloudCap, s.LocalUsed, s.LocalCap)
	fmt.Fprintf(o.stdout, "ready: %d threshold %d below %t\n", p.Ready.Count, p.Ready.Threshold, p.Ready.Below)
	fmt.Fprintf(o.stdout, "daemon_behind_main: %t roles_running: %t\n", p.DaemonBehindMain, p.RolesRunning)
	if p.CI.Status == "unavailable" {
		fmt.Fprintf(o.stdout, "ci: unavailable (%s)\n", p.CI.Reason)
	} else {
		fmt.Fprintf(o.stdout, "ci: %s %s %s %s\n", p.CI.Status, p.CI.Conclusion, p.CI.SHA, p.CI.URL)
	}
	// A count and one short line per record; --json keeps the full records.
	fmt.Fprintf(o.stdout, "tool_feedback: %d\n", len(p.ToolFeedback))
	for _, r := range p.ToolFeedback {
		fmt.Fprintf(o.stdout, "  #%d %s: %s\n", r.ID, r.Key, r.Title)
	}
	fmt.Fprintf(o.stdout, "owner_questions: %d adj, %d spec-check\n", len(p.OwnerQuestions.Adj), len(p.OwnerQuestions.SpecCheck))
	if p.OwnerHold {
		blockers, held := waveTickOwnerRows(p.OwnerQuestions)
		printOwnerGroups(o.stdout, blockers, held)
	} else {
		for _, r := range p.OwnerQuestions.Adj {
			fmt.Fprintf(o.stdout, "  #%d %s: %s\n", r.ID, r.Key, r.Title)
		}
		for _, q := range p.OwnerQuestions.SpecCheck {
			noun := "questions"
			if len(q.Keys) == 1 {
				noun = "question"
			}
			fmt.Fprintf(o.stdout, "  %s: %d %s (%s)\n", q.Item, len(q.Keys), noun, q.List)
		}
	}
	fmt.Fprintln(o.stdout, "next:")
	for _, n := range p.Next {
		fmt.Fprintf(o.stdout, "  %s: %s; %s\n", n.Action, n.Reason, n.Command)
	}
}
