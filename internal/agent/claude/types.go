// SPDX-License-Identifier: GPL-3.0-or-later

// Package claude is the Claude role adapter. It builds one `claude -p`
// command, runs it in its own process group, reads the stream-json events
// as they arrive and turns the output into a Round: session id, final text,
// usage, exit class and report. It knows nothing of the engine's state
// machine and makes no call by itself; Run starts whatever Spec.Bin names.
package claude

import (
	"encoding/json"
	"strings"
	"unicode"
)

// Class is how a round ended.
type Class string

const (
	// ClassOK: exit 0 and a successful result event, including permission denials.
	ClassOK Class = "ok"
	// ClassDenied: an unsuccessful round lists permission denials.
	ClassDenied Class = "denied"
	// ClassConnection is the sampled connection_failed result (adj 291).
	ClassConnection Class = "connection"
	// ClassOutOfCredits is the sampled vendor usage limit: a result text with
	// "You've hit your 5-hour limit" (testdata/vendors/claude/07-usage-limit,
	// S780). It falls back to the next lineup row, as grok's class does.
	ClassOutOfCredits Class = "out_of_credits"
	// ClassRateLimited is reserved for fallback (vendor.fallback). No real
	// sample exists, so nothing returns it yet (vendor.ratelimit-detection,
	// vendor.unsampled-classes). Auth failures and bad models have no class
	// either; they are unclassified until sampled.
	ClassRateLimited Class = "rate-limited"
	// ClassUnclassified: any other failure. The slice stops for the owner.
	ClassUnclassified Class = "unclassified"
)

// EventKind names the stream events the adapter reads.
type EventKind string

const (
	EventUsage     EventKind = "usage"
	EventInit      EventKind = "init"
	EventTextDelta EventKind = "text-delta"
	EventRateLimit EventKind = "rate-limit"
	EventResult    EventKind = "result"
	EventOther     EventKind = "other"
)

// Event is one parsed stream line.
type Event struct {
	ContextTokens int // current message input, including cached input; never cumulative
	Kind          EventKind
	Model         string // message start: the model the server reports
	SessionID     string
	Text          string  // EventTextDelta: the delta
	Result        *Result // EventResult
	Usage         Usage   // EventUsage: current message usage
	UsageStart    bool    // a new message begins
	Raw           json.RawMessage
}

// Usage is the token and cost part of a result event.
type Usage struct {
	InputTokens         int64
	OutputTokens        int64
	CacheCreationTokens int64
	CacheReadTokens     int64
	CostUSD             float64
}

// Denial is one entry of permission_denials.
type Denial struct {
	ToolName  string
	ToolUseID string
	ToolInput json.RawMessage
}

// denialDetailMax is the most characters a denial's detail holds, the
// trailing "..." included (adj #105).
const denialDetailMax = 200

// Detail is the text ork records for a denied call (adj #105): the command of
// a Bash call, else the file path of a file tool, else "". It never holds file
// content. CR and LF become spaces, then all other control characters are
// removed (adj #106). Text over 200 characters (after removal) is cut to 197
// characters and "...". The cap bounds the text only: a command can hold
// secrets, and they are not removed (docs/state.md).
func (d Denial) Detail() string {
	text := d.rawDetail()
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.NewReplacer("\r", " ", "\n", " ").Replace(text))
	return CapText(text)
}

// CapText cuts text to at most 200 characters, "..." included, when it is
// longer (adj #105). A recorded denial's command and deny reason both use it
// (S1731).
func CapText(text string) string {
	if r := []rune(text); len(r) > denialDetailMax {
		return string(r[:denialDetailMax-3]) + "..."
	}
	return text
}

// rawDetail is the command, else the file path, of the tool input, as sent.
func (d Denial) rawDetail() string {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(d.ToolInput, &fields); err != nil {
		return ""
	}
	if text := jsonString(fields["command"]); text != "" {
		return text
	}
	return jsonString(fields["file_path"])
}

// jsonString returns the string a raw JSON value holds, or "" when it holds
// none or is absent.
func jsonString(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return s
}

// Result is the `result` event.
type Result struct {
	SessionID      string
	Text           string
	Subtype        string
	IsError        bool
	APIErrorStatus *int
	APIError       string
	TerminalReason string
	Usage          Usage
	Denials        []Denial
	Raw            json.RawMessage
}

// ReportSource says where a report came from.
type ReportSource string

const (
	ReportFromFile   ReportSource = "file"
	ReportFromResult ReportSource = "result"
)

// Round is the adapter's result for one role round.
type Round struct {
	Command      []string // binary and arguments as started
	ExitCode     int      // -1 when the process was killed by a signal
	Class        Class
	Reason       string // one line saying why the class was chosen
	SessionID    string
	Text         string // the result event's text
	Usage        Usage
	Denials      []Denial
	Report       string
	ReportSource ReportSource
	Tail         string // the last Spec.TailBytes of streamed text
	Candidate    string // directory of the saved fixture candidate; empty for an ok round
	CandidateErr error  // set when saving the candidate failed
	Result       *Result
	Stdout       []byte
	Stderr       []byte
}

// Spec describes one round.
type Spec struct {
	HookCommand string   // claude-local and cloud write roles: ork hook pretool, bound to this daemon attempt
	AddDir      string   // additional directory for the exact progress-note permission
	TMPDir      string   // assigned process TMPDIR, separate from run assets
	RefsDir     string   // the run's read-only reference copies: --add-dir with no Edit or Write rule (adj 959)
	CitedPaths  []string // paths the slice cites outside the worktree: --add-dir (a file's parent) with no Edit or Write rule (adj 1029)
	Bin         string   // default "claude"
	Dir         string   // working directory
	Env         []string // full environment; nil inherits
	Prompt      string
	Model       string // omitted when empty
	Effort      string // omitted when empty
	ReadOnly    bool   // cloud: read-only allowlist, no mode flag (adj 489); claude-local: manual mode and read-only allowlist
	Allowlist   []string
	// WriteDir is the one directory a read-only role may write (S369, S667,
	// *proposed*): the UI pass's run temp dir, on claude and claude-local. Set,
	// it adds Edit and Write rules for this directory to Allowlist, and on
	// claude-local keeps the Edit and Write tools and adds --add-dir for it.
	// Empty, the role needs a non-empty Allowlist and gets no write rules. Both
	// cloud forms use --permission-prompts none and no mode flag (adj 489).
	WriteDir string
	// WriteTMP lets a read-only role write its own TMPDir (S510,
	// roles.read-only-temp-write, *proposed*): the reviewer. Set with a
	// TMPDir, Args adds --add-dir for it and Edit and Write rules for
	// everything under it, on cloud Claude and on claude-local. Unset, a
	// read-only role gets no write rule for TMPDir.
	WriteTMP   bool
	KeepSkills bool // keep the Skill tool and slash commands on every Claude role (a UI pass loads skills)
	// SystemPromptFile is the absolute path of the system prompt that replaces
	// Claude Code's default one (claude-local only; S364, *proposed*).
	SystemPromptFile string
	Resume           string // session id to resume
	ReportFile       string // read first when non-empty
	FixtureDir       string // default DefaultFixtureDir()
	TailBytes        int    // default 2048
	// OnStart reports the process group after Start and before Wait (adj #85).
	OnStart func(pgid int)
	OnEvent func(Event)
}
