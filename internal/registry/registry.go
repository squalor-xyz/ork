// SPDX-License-Identifier: GPL-3.0-or-later

// Package registry reads, validates and writes ork's project registry,
// projects.json (docs/state.md).
package registry

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Version is the projects.json version this package writes. It also reads
// version 1, which lacks daemon_idle_minutes, and version 2, which lacks owner
// and file_answers (S314, *proposed*); Load returns such a file as version 3,
// so the next Save writes version 3.
const Version = 3

// DefaultDaemonIdleMinutes is how long an idle daemon waits before it exits
// (daemon.idle). A daemon_idle_minutes of 0 means this default
// (registry.zero-values).
const DefaultDaemonIdleMinutes = 10

// Budgets caps a run. A zero value means unset.
type Budgets struct {
	Minutes int `json:"minutes,omitempty"`
	Tokens  int `json:"tokens,omitempty"`
}

// Permission is one role's allowlist. In JSON it is either a preset name
// (the string "read-only") or a list of allowed tool patterns. The exact
// pattern syntax per vendor waits on the vendor spike (docs/state.md).
type Permission struct {
	Preset string
	Allow  []string
}

// MarshalJSON writes the preset as a string, otherwise the list.
func (p Permission) MarshalJSON() ([]byte, error) {
	if p.Preset != "" {
		return json.Marshal(p.Preset)
	}
	allow := p.Allow
	if allow == nil {
		allow = []string{}
	}
	return json.Marshal(allow)
}

// UnmarshalJSON reads a string preset or a list of strings.
func (p *Permission) UnmarshalJSON(data []byte) error {
	var preset string
	if err := json.Unmarshal(data, &preset); err == nil {
		*p = Permission{Preset: preset}
		return nil
	}
	var allow []string
	if err := json.Unmarshal(data, &allow); err != nil {
		return errors.New("permission must be a string or a list of strings")
	}
	*p = Permission{Allow: allow}
	return nil
}

// FillPattern fills {id} with the item id and {id_lower} with its lowercase form.
// Other text, including unknown placeholders, stays unchanged.
func FillPattern(pattern, id string) string {
	return strings.NewReplacer("{id}", id, "{id_lower}", strings.ToLower(id)).Replace(pattern)
}

// ValidateUIPassSkills checks the optional skill list (S209, *proposed*).
// Names must be unique, nonblank, trimmed and free of commas, NUL, CR and LF.
// ork does not resolve them.
func ValidateUIPassSkills(skills []string) error {
	seen := map[string]int{}
	for i, name := range skills {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("ui_pass_skills: item %d name %q must not be blank", i+1, name)
		}
		if strings.ContainsRune(name, ',') {
			return fmt.Errorf("ui_pass_skills: name %q must not contain a comma", name)
		}
		if strings.ContainsAny(name, "\x00\r\n") {
			return fmt.Errorf("ui_pass_skills: name %q must not contain NUL, CR or LF", name)
		}
		if strings.TrimSpace(name) != name {
			return fmt.Errorf("ui_pass_skills: name %q must not have leading or trailing whitespace", name)
		}
		if first, ok := seen[name]; ok {
			return fmt.Errorf("ui_pass_skills: name %q is listed twice (items %d and %d)", name, first, i+1)
		}
		seen[name] = i + 1
	}
	return nil
}

// reviewerScriptForbidden holds the characters a reviewer_scripts item may not
// hold: quotes, a backslash, a comma, brackets, braces, glob and expansion
// characters, and shell operators. A script path must be one plain shell word.
const reviewerScriptForbidden = "\"'\\,()[]{}*?~#!$`;&|<>"

// ValidateReviewerScripts checks the reviewer_scripts list (S1123; adj 1266,
// *proposed* name). Each item is a clean relative path that names a file inside
// the project, with no white space, control character or character in
// reviewerScriptForbidden, and no item is listed twice. Whether the file exists
// is not checked. Each error starts with reviewer_scripts.
func ValidateReviewerScripts(scripts []string) error {
	seen := map[string]int{}
	for i, s := range scripts {
		n := i + 1
		switch {
		case strings.TrimSpace(s) == "":
			return fmt.Errorf("reviewer_scripts: item %d must not be blank", n)
		case strings.ContainsFunc(s, unicode.IsSpace) || strings.ContainsFunc(s, unicode.IsControl) || strings.ContainsAny(s, reviewerScriptForbidden):
			return fmt.Errorf("reviewer_scripts: item %d %q holds a character a shell word may not hold", n, s)
		case s == "." || !filepath.IsLocal(s):
			return fmt.Errorf("reviewer_scripts: item %d %q must name a file inside the project", n, s)
		case filepath.Clean(s) != s:
			return fmt.Errorf("reviewer_scripts: item %d %q is not clean", n, s)
		}
		if first, ok := seen[s]; ok {
			return fmt.Errorf("reviewer_scripts: %q is listed twice (items %d and %d)", s, first, n)
		}
		seen[s] = n
	}
	return nil
}

var specCheckRowName = regexp.MustCompile(`^r\d+$`)

// ValidateSpecCheckRows checks the optional spec check row list (S258,
// *proposed*). Each item is a matrix row id such as "r16", and no id is listed
// twice. ork does not check that the rows exist; the matrix is slicer's.
func ValidateSpecCheckRows(rows []string) error {
	return validateRoleRows("spec_check_rows", rows)
}

// ValidateUIPassRows checks ordered matrix row IDs without consulting slicer.
func ValidateUIPassRows(rows []string) error {
	return validateRoleRows("ui_pass_rows", rows)
}

func validateRoleRows(field string, rows []string) error {
	seen := map[string]int{}
	for i, id := range rows {
		if !specCheckRowName.MatchString(id) {
			return fmt.Errorf("%s: item %d %q is not a matrix row id such as r16", field, i+1, id)
		}
		if first, ok := seen[id]; ok {
			return fmt.Errorf("%s: %q is listed twice (items %d and %d)", field, id, first, i+1)
		}
		seen[id] = i + 1
	}
	return nil
}

// ValidateUIDoc checks a ui_doc value (S161, *proposed*). Empty means unset.
// Otherwise the value must be a relative path that stays inside the project
// and names a file below it, so "." and ".." are refused. Whether the file
// exists is not checked.
func ValidateUIDoc(path string) error {
	if path == "" {
		return nil
	}
	if strings.ContainsRune(path, 0) {
		return errors.New("ui_doc contains a NUL byte")
	}
	if filepath.IsAbs(path) {
		return fmt.Errorf("ui_doc %q must be relative to the project, not absolute", path)
	}
	if clean := filepath.Clean(path); clean == "." || !filepath.IsLocal(clean) {
		return fmt.Errorf("ui_doc %q must name a file inside the project", path)
	}
	return nil
}

// ValidatePattern checks a worktree_pattern or branch_pattern value (S161,
// *proposed*). Empty means unset. Otherwise it must hold {id} or {id_lower},
// so two items never plan the same worktree or branch. The placeholders are
// case sensitive, as FillPattern fills them.
func ValidatePattern(name, pattern string) error {
	if pattern == "" || strings.Contains(pattern, "{id}") || strings.Contains(pattern, "{id_lower}") {
		return nil
	}
	return fmt.Errorf("%s %q must contain {id} or {id_lower}", name, pattern)
}

// ValidateEnvLine checks one environment_lines entry (S174, *proposed*). It
// must hold text, and be one line without a NUL byte.
func ValidateEnvLine(line string) error {
	if strings.TrimSpace(line) == "" {
		return errors.New("environment_lines entry is blank")
	}
	if strings.ContainsAny(line, "\x00\r\n") {
		return errors.New("environment_lines entry must be one line without a NUL byte")
	}
	return nil
}

// ValidateVendorEnv checks one vendor_env entry (S174, *proposed*): a vendor
// name of [a-z0-9_-], a key that is a shell name ([A-Za-z_][A-Za-z0-9_]*), and
// a value without a NUL byte. The errors never quote the value.
func ValidateVendorEnv(vendor, key, value string) error {
	if vendor == "" || strings.ContainsFunc(vendor, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-')
	}) {
		return fmt.Errorf("vendor_env vendor %q must be one or more of a-z, 0-9, _ and -", vendor)
	}
	if !isShellName(key) {
		return fmt.Errorf("vendor_env key %q for %s must be a shell name ([A-Za-z_][A-Za-z0-9_]*)", key, vendor)
	}
	if strings.ContainsRune(value, 0) {
		return fmt.Errorf("vendor_env value for %s:%s contains a NUL byte", vendor, key)
	}
	return nil
}

func isShellName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_'
		if !letter && (i == 0 || r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// ValidatePermissionEntry checks one permissions entry (S174, *proposed*): the
// preset "read-only", or a list of patterns that are not blank and hold no NUL
// byte or newline. The pattern syntax per vendor stays unchecked
// (docs/state.md). Whether the role may have an allowlist is
// engine.ResolvePermission's call, not this one's.
func ValidatePermissionEntry(role string, p Permission) error {
	name := "permissions." + role
	switch {
	case p.Preset != "" && len(p.Allow) > 0:
		return fmt.Errorf("%s must be the preset read-only or a list of patterns, not both", name)
	case p.Preset != "":
		if p.Preset != "read-only" {
			return fmt.Errorf("%s: unknown preset %q (the only preset is read-only)", name, p.Preset)
		}
		return nil
	case len(p.Allow) == 0:
		return fmt.Errorf("%s must be the preset read-only or a non-empty list of patterns", name)
	}
	return ValidatePatterns(name, p.Allow)
}

// ValidatePatterns checks a list of tool patterns (S346, *proposed*): none is
// blank, none holds a NUL byte or newline. name opens the error. It is the
// check of a permissions entry's list, and of ork retry --allow.
func ValidatePatterns(name string, patterns []string) error {
	for _, pat := range patterns {
		if strings.TrimSpace(pat) == "" {
			return fmt.Errorf("%s has a blank pattern", name)
		}
		if strings.ContainsAny(pat, "\x00\r\n") {
			return fmt.Errorf("%s has a pattern with a NUL byte or a newline", name)
		}
	}
	return nil
}

// ValidateHelpCommand checks the command prefix used for spec-check CLI help.
// It cannot join shell commands, split an allowedTools list or widen a pattern.
func ValidateHelpCommand(cmd string) error {
	if strings.TrimSpace(cmd) != cmd || strings.Contains(cmd, "--help") {
		return errors.New("help_command must have no edge whitespace or --help")
	}
	if strings.ContainsAny(cmd, "\x00\r\n\t;|&<>$`\"'()*,\\") {
		return errors.New("help_command contains a forbidden shell or pattern character")
	}
	return nil
}

// ValidateRefBundle checks the ref_bundle list (S1420; adj 1014,
// roles.reference-bundle): each path is non-blank, has no NUL byte, is absolute
// and clean, and has a base name other than "/"; no two paths share a base
// name, because the files are copied flat. Each error starts with ref_bundle
// and names the path.
func ValidateRefBundle(paths []string) error {
	seen := map[string]string{}
	for _, p := range paths {
		switch {
		case strings.ContainsRune(p, 0):
			return fmt.Errorf("ref_bundle path %q has a NUL byte", p)
		case !filepath.IsAbs(p):
			return fmt.Errorf("ref_bundle path %q is not absolute", p)
		case filepath.Clean(p) != p:
			return fmt.Errorf("ref_bundle path %q is not clean", p)
		}
		base := filepath.Base(p)
		if base == string(filepath.Separator) {
			return fmt.Errorf("ref_bundle path %q has no file name", p)
		}
		if first, dup := seen[base]; dup {
			return fmt.Errorf("ref_bundle paths %q and %q share the base name %q", first, p, base)
		}
		seen[base] = p
	}
	return nil
}

// ValidateArtifactSlug checks an artifact slug (S1589; adj 1072): empty, which
// means unset, or 36 characters in the form 8-4-4-4-12 of lowercase hex digits
// and hyphens. Load does not apply it, so a hand-edited file still loads.
func ValidateArtifactSlug(s string) error {
	if s == "" {
		return nil
	}
	ok := len(s) == 36
	for i := 0; ok && i < len(s); i++ {
		switch i {
		case 8, 13, 18, 23:
			ok = s[i] == '-'
		default:
			ok = strings.IndexByte("0123456789abcdef", s[i]) >= 0
		}
	}
	if !ok {
		return fmt.Errorf("artifact slug %q is not in the form 8-4-4-4-12 of lowercase hex digits", s)
	}
	return nil
}

// Project is one registry entry. Fields other than Name, Path and Adj are
// optional; a zero value means unset and is not written. WorktreePattern and
// BranchPattern accept {id} and {id_lower} (S124, *proposed*).
type Project struct {
	Name            string `json:"name"`
	Path            string `json:"path"`
	Adj             bool   `json:"adj"`
	Cap             int    `json:"cap,omitempty"`
	WorktreePattern string `json:"worktree_pattern,omitempty"`
	BranchPattern   string `json:"branch_pattern,omitempty"`
	CheckCommand    string `json:"check_command,omitempty"`
	ContractProbe   string `json:"contract_probe,omitempty"` // adj 484: optional read-only relay contract command, run before fast-forward
	// S1197, adj 979: a command run in the worktree after the installed `slicer check` in every check; its output is logged beside it for the reviewer and never decides the check.
	SlicerCheckCommand string `json:"slicer_check_command,omitempty"`
	BuildCommand       string `json:"build_command,omitempty"` // S315, proposed: explicit self-host rebuild only
	// AutoRebuild lets the daemon of a self-host project rebuild and restart
	// itself after a landing that leaves it behind main (S431, *proposed*; adj
	// 464). Off by default. It needs a non-empty BuildCommand and a self-host
	// project; the daemon checks the second when it is set.
	AutoRebuild bool `json:"auto_rebuild,omitempty"`
	// RoundCheckCommand is a faster check command for the checks after
	// implementer rounds (S285, *proposed*). Empty means CheckCommand runs
	// everywhere. CheckCommand still runs after a green round check, before
	// review or the gate, and at the landing re-check.
	RoundCheckCommand string `json:"round_check_command,omitempty"`
	// NoVerifyCheck says the check commands were stored with `projects set
	// --no-verify` (S295, *proposed*; owner decision 2026-11-10): the static
	// check of the command is skipped at run setup and in the implement step.
	// A change of either check command without --no-verify clears it.
	NoVerifyCheck    bool                         `json:"no_verify_check,omitempty"`
	CheckMinutes     int                          `json:"check_minutes,omitempty"`
	EnvironmentLines []string                     `json:"environment_lines,omitempty"`
	Budgets          Budgets                      `json:"budgets,omitzero"`
	Permissions      map[string]Permission        `json:"permissions,omitempty"`
	VendorEnv        map[string]map[string]string `json:"vendor_env,omitempty"`
	// Push says ork pushes the base branch after it lands a slice (S119,
	// *proposed*; adj 162). Off by default; the owner turns it on per project.
	Push bool `json:"push,omitempty"`
	// WakeCommit says a relay wake commits tracking files (S803; adj 806,
	// decided). Off by default, the same as push. Absent means off.
	WakeCommit bool `json:"wake_commit,omitempty"`
	// FileLater says a relay wake files every open later finding (S809; adj
	// 808, decided). Off by default, the same as push and wake_commit. Absent
	// means off. A started run does not read it.
	FileLater bool `json:"file_later,omitempty"`
	// WakeRefile says a relay wake re-files the local-only slices and open asks
	// after an ID clash with origin (S1821; adj 1220, filing.refile-trigger). Off
	// by default and absent when off. When off, the wake only reports a clash and
	// names ork refile. A started run does not read it.
	WakeRefile bool `json:"wake_refile,omitempty"`
	// UIDoc is the path, relative to the project, of the project's UI design
	// doc (S136, *proposed*). The UI pass's brief names it. Empty means the
	// brief tells the pass to find the project's own UI docs.
	UIDoc string `json:"ui_doc,omitempty"`
	// HelpCommand is the project's own CLI command prefix, run from the project
	// root (S1090; adj 918 and 923, decided). Empty means none.
	HelpCommand string `json:"help_command,omitempty"`

	// RefBundle lists absolute paths of reference files that ork copies
	// read-only into every run's refs dir at launch (S1420; adj 1014,
	// roles.reference-bundle). A started run does not copy it again: it reads only the
	// base names, for the Port modules not staged warning (S1221).
	RefBundle []string `json:"ref_bundle,omitempty"`

	// ReportArtifact is the slug of the artifact that holds this project's
	// published relay report (S1589; adj 1072). ork dashboard publish lists it
	// in publish.json; no run reads it. Empty means the project has no
	// published page.
	ReportArtifact string `json:"report_artifact,omitempty"`

	// UIPassSkills names skills a Claude UI pass is advised to load (S209, *proposed*).
	UIPassSkills []string `json:"ui_pass_skills,omitempty"`

	// ReviewerScripts names project scripts a claude or claude-local reviewer and
	// gate may run as python3 -I -B WORKTREE/SCRIPT, with any arguments (S1123,
	// *proposed*; adj 1266). Each item is a clean relative path inside the project.
	// Empty means none.
	ReviewerScripts []string `json:"reviewer_scripts,omitempty"`

	// FeedbackFor names the tools whose tool feedback this project receives,
	// as slugs (S1763, *proposed*). A tool listed here resolves to this
	// project before the project registered under the tool's name.
	FeedbackFor []string `json:"feedback_for,omitempty"`

	// SpecCheckRows names the matrix rows the spec check runs on, in order
	// (S258, *proposed*): the first row with an adapter runs and the next is
	// its fallback. Every row listed stays out of the reviewer and gate
	// chains. Unset means every row named by a Spec check row rule, in rule order.
	SpecCheckRows []string `json:"spec_check_rows,omitempty"`

	// UIPassRows selects UI pass rows in order; empty uses the rule defaults.
	// Every listed row stays out of reviewer and gate chains (S344).
	UIPassRows []string `json:"ui_pass_rows,omitempty"`

	// Bell controls every terminal bell for this project (S100, *proposed*).
	Bell *bool `json:"bell,omitempty"`
	// Muted leaves the project's asks out of ork status, the web dashboard and
	// the TUI's Needs you list; they stay open (S1204).
	Muted bool `json:"muted,omitempty"`
	// NotifyCommand stores the owner's notification command (S311, proposed).
	NotifyCommand string `json:"notify_command,omitempty"`

	// AutoLand says ork approves and lands a run whose gate passes with no open
	// owner finding and green checks, with no `ork approve` call (S331,
	// *proposed*; adj 281). Absent means on; false is the opt-out.
	AutoLand *bool `json:"auto_land,omitempty"`

	// Auto says the project is on the autopilot allowlist (S1594; adj 1069,
	// adj 1070). Off by default.
	Auto bool `json:"auto,omitempty"`

	// AutoAnswer says ork answers a routine owner question that recommends a keep
	// option, when a role marks it routine (S1899; adj 1270). Off by default.
	AutoAnswer bool `json:"auto_answer,omitempty"`

	// AutoAnswerRoutine (S2142; adj 1410) says ork answers a question a role marks
	// routine, under the owner's standing delegation. Off by default.
	AutoAnswerRoutine bool `json:"auto_answer_routine,omitempty"`

	// SpecAheadBuffer is the number of ready slices the autopilot keeps specced
	// ahead (S1898; adj 1175). Zero means unset: SpecAheadBufferOr gives 8.
	SpecAheadBuffer int `json:"spec_ahead_buffer,omitempty"`

	// LocalTrial is the counted local size trial (S2211; adj 1458, 1459).
	LocalTrial *LocalTrial `json:"local_trial,omitempty"`

	// MatrixUnpinned says the project's role matrix is not pinned to ork's: a
	// sync leaves it alone (S2210; adj 1455, adj 1457). Absent means pinned.
	MatrixUnpinned bool `json:"matrix_unpinned,omitempty"`
	// MatrixMark is the digest of the rows and rules that came from ork at the
	// last sync (S2210; adj 1457). Empty means never synced.
	MatrixMark string `json:"matrix_mark,omitempty"`
	// MatrixDrifted says the matrix was edited in the pinned project, so the sync
	// stopped until the owner unpins or re-syncs it (S2210; adj 1455, adj 1457).
	MatrixDrifted bool `json:"matrix_drifted,omitempty"`
}

// LocalTrial is a counted project setting giving the next Runs slices of Size
// to the local implementer whole (S2211; adj 1458, 1459).
type LocalTrial struct {
	Size  string    `json:"size"`
	Runs  int       `json:"runs"`
	SetAt time.Time `json:"set_at"`
}

// ParseLocalTrial parses SIZE:N with SIZE one of S, M or L and N a positive
// integer (S2211; adj 1459).
func ParseLocalTrial(s string) (LocalTrial, error) {
	size, n, ok := strings.Cut(s, ":")
	if !ok || (size != "S" && size != "M" && size != "L") {
		return LocalTrial{}, fmt.Errorf("local_trial: want SIZE:N with SIZE S, M or L, got %q", s)
	}
	runs, err := strconv.Atoi(n)
	if err != nil || runs < 1 {
		return LocalTrial{}, fmt.Errorf("local_trial: N must be a positive integer, got %q", s)
	}
	return LocalTrial{Size: size, Runs: runs}, nil
}

// SpecAheadBufferOr is the spec-ahead buffer of the project: SpecAheadBuffer,
// or 8 when it is unset (S1898; adj 1175; the default of adj 1138).
func (p Project) SpecAheadBufferOr() int {
	if p.SpecAheadBuffer == 0 {
		return 8
	}
	return p.SpecAheadBuffer
}

// MaskedValue replaces every vendor_env value in a result that leaves the
// daemon (S192, adj 701, adj 708).
const MaskedValue = "***"

// WithMaskedVendorEnv returns a copy of the project whose vendor_env values
// are all MaskedValue (S192, adj 701). The vendors and keys stay. The receiver
// and its maps are not changed. A project with no vendor_env keeps nil.
func (p Project) WithMaskedVendorEnv() Project {
	if p.VendorEnv == nil {
		return p
	}
	masked := make(map[string]map[string]string, len(p.VendorEnv))
	for vendor, keys := range p.VendorEnv {
		m := make(map[string]string, len(keys))
		for key := range keys {
			m[key] = MaskedValue
		}
		masked[vendor] = m
	}
	p.VendorEnv = masked
	return p
}

// BellOn reports whether the project rings the bell; absent means on.
func (p Project) BellOn() bool { return p.Bell == nil || *p.Bell }

// AutoLandOn reports whether ork lands a passing run without an approve call;
// absent means on (adj 281).
func (p Project) AutoLandOn() bool { return p.AutoLand == nil || *p.AutoLand }

// File is the content of projects.json.
type File struct {
	Version      int       `json:"version"`
	GlobalCap    int       `json:"global_cap,omitempty"`
	LocalSlotCap int       `json:"local_slot_cap,omitempty"` // zero means unset: DefaultLocalSlotCap, 2 (S2138; adj 1342)
	Projects     []Project `json:"projects"`

	// DaemonIdleMinutes is new in version 2. Zero means unset.
	DaemonIdleMinutes int `json:"daemon_idle_minutes,omitempty"`

	// Owner and FileAnswers are new in version 3 (S314, *proposed*). Owner is
	// the name ork files spec-question answers under in adj when
	// ADJ_DECIDED_BY is not set; empty means unset. FileAnswers false turns
	// that filing off; absent means on.
	Owner       string `json:"owner,omitempty"`
	FileAnswers *bool  `json:"file_answers,omitempty"`

	// DashboardArtifact is the slug of the artifact that holds the published
	// all-projects dashboard page (S1589; adj 1072). Empty means unset.
	DashboardArtifact string `json:"dashboard_artifact,omitempty"`

	// VendorOutMinutes is how long an automatic out mark of a vendor lasts, by
	// vendor name, in minutes (S1533; adj 1043). Absent or 0 means the default:
	// 120 for codex and 60 for the others. No version bump, as for
	// DashboardArtifact.
	VendorOutMinutes map[string]int `json:"vendor_out_minutes,omitempty"`
}

// FileAnswersOn reports whether ork files answers in adj; absent means on.
func (f *File) FileAnswersOn() bool { return f.FileAnswers == nil || *f.FileAnswers }

// fileV1 is the version 1 shape. Decoding a version 1 file into it keeps the
// strict-key rule: a key added in version 2 is unknown there.
type fileV1 struct {
	Version   int       `json:"version"`
	GlobalCap int       `json:"global_cap,omitempty"`
	Projects  []Project `json:"projects"`
}

// fileV2 is the version 2 shape: a key added in version 3 is unknown there.
type fileV2 struct {
	Version           int       `json:"version"`
	GlobalCap         int       `json:"global_cap,omitempty"`
	Projects          []Project `json:"projects"`
	DaemonIdleMinutes int       `json:"daemon_idle_minutes,omitempty"`
}

// VersionError reports a file version this package does not know.
type VersionError struct{ Got int }

func (e *VersionError) Error() string {
	return fmt.Sprintf("unknown registry version %d (this ork reads versions 1, 2 and %d)", e.Got, Version)
}

// DefaultPath returns $XDG_CONFIG_HOME/ork/projects.json, else
// ~/.config/ork/projects.json.
func DefaultPath() (string, error) {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "ork", "projects.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "ork", "projects.json"), nil
}

// Load reads and validates the registry at path. A missing file returns an
// empty registry without creating a file or directory.
func Load(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &File{Version: Version, Projects: []Project{}}, nil
	}
	if err != nil {
		return nil, err
	}
	var head struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return nil, fmt.Errorf("registry %s: %w", path, err)
	}
	if head.Version < 1 || head.Version > Version {
		return nil, fmt.Errorf("registry %s: %w", path, &VersionError{Got: head.Version})
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var f File
	switch head.Version {
	case 1:
		var v1 fileV1
		if err := dec.Decode(&v1); err != nil {
			return nil, fmt.Errorf("registry %s: %w", path, err)
		}
		f = File{Version: Version, GlobalCap: v1.GlobalCap, Projects: v1.Projects}
	case 2:
		var v2 fileV2
		if err := dec.Decode(&v2); err != nil {
			return nil, fmt.Errorf("registry %s: %w", path, err)
		}
		f = File{Version: Version, GlobalCap: v2.GlobalCap, Projects: v2.Projects, DaemonIdleMinutes: v2.DaemonIdleMinutes}
	default:
		if err := dec.Decode(&f); err != nil {
			return nil, fmt.Errorf("registry %s: %w", path, err)
		}
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("registry %s: trailing data after the JSON object", path)
	}
	if err := f.Validate(); err != nil {
		return nil, fmt.Errorf("registry %s: %w", path, err)
	}
	return &f, nil
}

// Validate checks the version and the project entries.
func (f *File) Validate() error {
	if f.Version != Version {
		return &VersionError{Got: f.Version}
	}
	if f.GlobalCap < 0 {
		return errors.New("global_cap must not be negative")
	}
	if f.LocalSlotCap < 0 {
		return errors.New("local_slot_cap must not be negative")
	}
	if f.DaemonIdleMinutes < 0 {
		return errors.New("daemon_idle_minutes must not be negative")
	}
	for _, vendor := range slices.Sorted(maps.Keys(f.VendorOutMinutes)) {
		if f.VendorOutMinutes[vendor] < 0 {
			return fmt.Errorf("vendor_out_minutes: %s must not be negative", vendor)
		}
	}
	seen := map[string]bool{}
	for i, p := range f.Projects {
		if p.Name == "" {
			return fmt.Errorf("project %d: name is empty", i)
		}
		if seen[p.Name] {
			return fmt.Errorf("project %q: duplicate name", p.Name)
		}
		seen[p.Name] = true
		if err := ValidateUIPassSkills(p.UIPassSkills); err != nil {
			return fmt.Errorf("project %q: %w", p.Name, err)
		}
		if err := ValidateReviewerScripts(p.ReviewerScripts); err != nil {
			return fmt.Errorf("project %q: %w", p.Name, err)
		}
		if err := ValidateSpecCheckRows(p.SpecCheckRows); err != nil {
			return fmt.Errorf("project %q: %w", p.Name, err)
		}
		if err := ValidateUIPassRows(p.UIPassRows); err != nil {
			return fmt.Errorf("project %q: %w", p.Name, err)
		}
		if !filepath.IsAbs(p.Path) {
			return fmt.Errorf("project %q: path %q is not absolute", p.Name, p.Path)
		}
		if p.Cap < 0 || p.CheckMinutes < 0 || p.Budgets.Minutes < 0 || p.Budgets.Tokens < 0 {
			return fmt.Errorf("project %q: cap, check_minutes and budgets must not be negative", p.Name)
		}
	}
	return nil
}

// writeTemp writes the data to the temporary file. Tests replace it to inject
// a write failure.
var writeTemp = func(f *os.File, data []byte) error {
	_, err := f.Write(data)
	return err
}

// Save validates f and writes it to path atomically: a temporary file in the
// same directory, then a rename. On any failure the old file is untouched and
// no temporary file is left behind.
func Save(path string, f *File) error {
	if err := f.Validate(); err != nil {
		return fmt.Errorf("registry %s: %w", path, err)
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".projects-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	fail := func(err error) error {
		tmp.Close()
		os.Remove(tmpName)
		return fmt.Errorf("registry %s: %w", path, err)
	}
	if err := writeTemp(tmp, data); err != nil {
		return fail(err)
	}
	// 0600: vendor_env holds values other users of the machine must not read
	// (S192, adj 701). The rename replaces an older 0644 file.
	if err := tmp.Chmod(0o600); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("registry %s: %w", path, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("registry %s: %w", path, err)
	}
	return nil
}

// DaemonIdle returns how long an idle daemon waits before it exits. An unset
// daemon_idle_minutes gives DefaultDaemonIdleMinutes.
func (f *File) DaemonIdle() time.Duration {
	if f.DaemonIdleMinutes <= 0 {
		return DefaultDaemonIdleMinutes * time.Minute
	}
	return time.Duration(f.DaemonIdleMinutes) * time.Minute
}
