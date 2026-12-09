// SPDX-License-Identifier: GPL-3.0-or-later

// Package handoff is the session handoff snapshot (S1585; adj 1061,
// state.session-handoff): what a new tick session needs to go on after a stop,
// a crash or a context clear. Code writes it, with no model call.
package handoff

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Version is the format of handoff.json.
const Version = 1

// The snapshot's directory under ork's state directory, its files, and the name
// of the markdown copy in a .scratch directory.
const (
	DirName      = "handoff"
	JSONName     = "handoff.json"
	MarkdownName = "handoff.md"
	PromptName   = "prompt.md"
	ScratchName  = "handoff-latest.md"
)

// NextSuffix is how a wait of the daemon's status names the command that moves
// the run on.
const NextSuffix = "; next: "

// under starts a line below a run's line. It is deep enough that free text there
// cannot start a markdown block.
const under = "\n      "

// Snapshot is one handoff.
type Snapshot struct {
	Version    int         `json:"version"`
	SavedAt    time.Time   `json:"saved_at"`
	SavedBy    string      `json:"saved_by"` // "tick" or "daemon"
	BuildID    string      `json:"build_id"`
	Slots      Slots       `json:"slots"`
	VendorsOut []VendorOut `json:"vendors_out,omitempty"`
	Prompt     string      `json:"prompt,omitempty"` // adj 1073: the text last stored with save --prompt
	Projects   []Project   `json:"projects"`
}

// Slots is the cap slots held and the caps.
type Slots struct {
	CloudUsed int `json:"cloud_used"`
	CloudCap  int `json:"cloud_cap"`
	LocalUsed int `json:"local_used"`
	LocalCap  int `json:"local_cap"`
}

// VendorOut is a vendor the daemon remembers as out. A zero Until holds until
// the owner says the vendor is back.
type VendorOut struct {
	Vendor string    `json:"vendor"`
	Reason string    `json:"reason,omitempty"`
	Since  time.Time `json:"since"`
	Until  time.Time `json:"until,omitzero"`
}

// Project is one project's part. A read that failed leaves its field empty and
// says why: ReadyError, UnpushedError, and Errors for the status parts.
type Project struct {
	Name          string         `json:"name"`
	Path          string         `json:"path"`
	BehindMain    bool           `json:"behind_main"`
	Runs          []Run          `json:"runs,omitempty"`
	Unlanded      []string       `json:"unlanded,omitempty"` // ids of the committed runs in Runs that are not landed
	Unpushed      int            `json:"unpushed"`
	UnpushedError string         `json:"unpushed_error,omitempty"`
	OpenAsks      []Ask          `json:"open_asks,omitempty"`
	Held          []Held         `json:"held,omitempty"`
	SpecQuestions []SpecQuestion `json:"spec_questions,omitempty"`
	Ready         []Ready        `json:"ready,omitempty"`
	ReadyError    string         `json:"ready_error,omitempty"`
	Errors        []string       `json:"errors,omitempty"`
}

// Run is one run that is not final, or is committed and not landed.
type Run struct {
	ID          string    `json:"id"`
	Item        string    `json:"item"`
	Parent      string    `json:"parent,omitempty"`
	Sliver      string    `json:"sliver,omitempty"` // "2 of 4"
	State       string    `json:"state"`
	Role        string    `json:"role,omitempty"` // of the latest role record
	Round       int       `json:"round"`
	FixRounds   int       `json:"fix_rounds"`
	Worktree    string    `json:"worktree,omitempty"`
	Branch      string    `json:"branch,omitempty"`
	Question    string    `json:"question,omitempty"`
	QuestionKey string    `json:"question_key,omitempty"`
	Wait        string    `json:"wait,omitempty"`
	UpdatedAt   time.Time `json:"updated_at,omitzero"`
}

// Ask is an open adj record.
type Ask struct {
	ID    int    `json:"id"`
	Key   string `json:"key,omitempty"`
	Title string `json:"title"`
}

// Held is an item that waits for the owner.
type Held struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// SpecQuestion is an item with open spec-check questions.
type SpecQuestion struct {
	Item string   `json:"item"`
	Keys []string `json:"keys"`
}

// Ready is an item of slicer's parallel plan.
type Ready struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Wave  int    `json:"wave"`
}

// Markdown renders the snapshot as the page `ork handoff resume` prints. Times
// are in the zone of SavedAt.
func Markdown(s Snapshot) []byte {
	var b bytes.Buffer
	at := func(t time.Time) string { return t.In(s.SavedAt.Location()).Format("2006-01-02 15:04 MST") }
	b.WriteString("# ork handoff\n\n## Saved\n\n")
	fmt.Fprintf(&b, "- %s by %s, build %s\n", at(s.SavedAt), line(s.SavedBy), line(s.BuildID))

	b.WriteString("\n## Caps and vendors\n\n")
	fmt.Fprintf(&b, "- slots: cloud %d of %d, local %d of %d\n",
		s.Slots.CloudUsed, s.Slots.CloudCap, s.Slots.LocalUsed, s.Slots.LocalCap)
	if len(s.VendorsOut) == 0 {
		b.WriteString("- vendors out: none\n")
	}
	for _, v := range s.VendorsOut {
		until := "back"
		if !v.Until.IsZero() {
			until = at(v.Until)
		}
		fmt.Fprintf(&b, "- %s out until %s", line(v.Vendor), until)
		if v.Reason != "" {
			fmt.Fprintf(&b, ": %s", line(v.Reason))
		}
		b.WriteString("\n")
	}

	b.WriteString("\n## Tick prompt\n\n")
	if s.Prompt == "" {
		b.WriteString("none stored\n")
	} else {
		fenced(&b, s.Prompt)
	}

	for _, p := range s.Projects {
		project(&b, p, at)
	}
	return b.Bytes()
}

func project(b *bytes.Buffer, p Project, at func(time.Time) string) {
	fmt.Fprintf(b, "\n## Project %s\n\n", line(p.Name))
	if p.Path != "" {
		fmt.Fprintf(b, "- path: %s\n", line(p.Path))
	}
	if p.BehindMain {
		b.WriteString("- the daemon's build is behind main\n")
	}
	for _, e := range p.Errors {
		fmt.Fprintf(b, "- not read: %s\n", line(e))
	}

	var running, unlanded []string
	for _, r := range p.Runs {
		if slices.Contains(p.Unlanded, r.ID) {
			unlanded = append(unlanded, runLine(r, at))
		} else {
			running = append(running, runLine(r, at))
		}
	}
	list(b, "Running", running)
	list(b, "Unlanded", unlanded)

	unpushed := fmt.Sprintf("%d commits", p.Unpushed)
	if p.Unpushed == 1 {
		unpushed = "1 commit"
	}
	if p.UnpushedError != "" {
		unpushed = "not read: " + line(p.UnpushedError)
	} else if p.Path == "" {
		unpushed = "not read"
	}
	list(b, "Unpushed", []string{unpushed})

	var asks []string
	for _, a := range p.OpenAsks {
		asks = append(asks, fmt.Sprintf("ask %d %s: %s", a.ID, line(a.Key), line(a.Title)))
	}
	for _, h := range p.Held {
		asks = append(asks, fmt.Sprintf("held %s: %s", line(h.ID), line(h.Title)))
	}
	for _, q := range p.SpecQuestions {
		asks = append(asks, fmt.Sprintf("spec questions on %s: %s", line(q.Item), line(strings.Join(q.Keys, ", "))))
	}
	list(b, "Open asks", asks)

	var ready []string
	if p.ReadyError != "" {
		ready = append(ready, "not read: "+line(p.ReadyError))
	}
	for _, r := range p.Ready {
		ready = append(ready, fmt.Sprintf("%s (wave %d): %s", line(r.ID), r.Wave, line(r.Title)))
	}
	list(b, "Ready", ready)
}

// runLine is a run's line and, under it, what it waits for: one line each, the
// command last. The first line of its question is on the run's line and is not
// said again.
func runLine(r Run, at func(time.Time) string) string {
	item := line(r.Item)
	if r.Sliver != "" {
		item += " sliver " + line(r.Sliver)
	}
	if r.Parent != "" {
		item += " of " + line(r.Parent)
	}
	state := line(r.State)
	if r.Role != "" {
		state += " (" + line(r.Role) + ")"
	}
	parts := []string{fmt.Sprintf("%s %s %s", line(r.ID), item, state),
		fmt.Sprintf("round %d", r.Round), fmt.Sprintf("fix rounds %d", r.FixRounds)}
	if r.Worktree != "" {
		parts = append(parts, "worktree "+line(r.Worktree))
	}
	if r.Branch != "" {
		parts = append(parts, "branch "+line(r.Branch))
	}
	asked := lines(r.Question)
	if len(asked) > 0 {
		q := "question: " + asked[0]
		if r.QuestionKey != "" {
			q += " (key " + line(r.QuestionKey) + ")"
		}
		parts = append(parts, q)
	} else if r.QuestionKey != "" {
		parts = append(parts, "key "+line(r.QuestionKey))
	}
	if !r.UpdatedAt.IsZero() {
		parts = append(parts, "last change "+at(r.UpdatedAt))
	}

	out := []string{strings.Join(parts, ", ")}
	said := map[string]bool{}
	for i, l := range asked {
		said[l] = true
		if i > 0 {
			out = append(out, l)
		}
	}
	wait := lines(r.Wait)
	next := ""
	if n := len(wait) - 1; n >= 0 {
		if i := strings.LastIndex(wait[n], NextSuffix); i >= 0 {
			wait[n], next = wait[n][:i], wait[n][i+len(NextSuffix):]
		}
	}
	for i, l := range wait {
		if said[strings.TrimPrefix(l, "Question: ")] {
			continue
		}
		if i == 0 && len(asked) == 0 {
			l = "wait: " + l
		}
		out = append(out, l)
	}
	if next != "" {
		out = append(out, "next: "+next)
	}
	return strings.Join(out, under)
}

// lines is the non-empty lines of free text, each made safe by line.
func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = line(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func list(b *bytes.Buffer, heading string, lines []string) {
	fmt.Fprintf(b, "\n### %s\n\n", heading)
	if len(lines) == 0 {
		b.WriteString("none\n")
	}
	for _, l := range lines {
		fmt.Fprintf(b, "- %s\n", l)
	}
}

// line puts free text on one line and drops control and format codes.
func line(s string) string {
	return strings.Join(strings.Fields(printable(s)), " ")
}

// printable drops every control and format code but newline and tab.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) {
			return -1
		}
		return r
	}, s)
}

// fenced writes text as a code block whose fence is longer than any run of
// backticks in it, so the text cannot close the block.
func fenced(b *bytes.Buffer, text string) {
	text = strings.TrimRight(printable(text), "\n")
	longest, run := 2, 0
	for _, r := range text {
		if r == '`' {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("`", longest+1)
	fmt.Fprintf(b, "%stext\n%s\n%s\n", fence, text, fence)
}

// WriteFile replaces path with data through a temp file in the same directory
// and a rename, so a reader never sees half a file.
func WriteFile(path string, data []byte) (err error) {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(f.Name())
		}
	}()
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Write puts handoff.json and handoff.md in dir and, when scratch is not empty,
// the markdown at scratch. Each save replaces the last.
func Write(dir string, s Snapshot, scratch string) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	md := Markdown(s)
	if err := WriteFile(filepath.Join(dir, JSONName), append(data, '\n')); err != nil {
		return err
	}
	if err := WriteFile(filepath.Join(dir, MarkdownName), md); err != nil {
		return err
	}
	if scratch == "" {
		return nil
	}
	if err := WriteFile(scratch, md); err != nil {
		return fmt.Errorf("snapshot saved, but not the copy at %s: %w", scratch, err)
	}
	return nil
}

// Read returns the snapshot in dir. A directory with none gives an error that
// is os.ErrNotExist.
func Read(dir string) (*Snapshot, error) {
	data, err := os.ReadFile(filepath.Join(dir, JSONName))
	if err != nil {
		return nil, err
	}
	var s Snapshot
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(dir, JSONName), err)
	}
	return &s, nil
}
