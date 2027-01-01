// SPDX-License-Identifier: GPL-3.0-or-later

package roles

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// knownPlaceholders are the only {{name}} tokens a prompt may hold. The
// engine fills them (S04); roles.go lists them in its top comment.
var knownPlaceholders = []string{"report_path", "slice_id", "temp_dir", "worktree", "renders_dir"}

// Run go test ./internal/roles -update to rewrite the prompt goldens.
var update = flag.Bool("update", false, "rewrite the golden files")

// TestPromptGoldens pins the whole text of every prompt the package loads
// (adj 1118, tests.prompt-golden): one golden file per prompt in
// testdata/golden. The loaders return the embedded files, so a changed prompt
// shows as a diff in the golden file after go test ./internal/roles -update.
func TestPromptGoldens(t *testing.T) {
	local, err := LocalImplementerPrompt()
	if err != nil {
		t.Fatal(err)
	}
	loaded := map[string]string{
		"carve":             CarvePrompt(),
		"help":              HelpPrompt(),
		"implementer-local": local,
		"local-system":      LocalSystemPrompt(),
	}
	for _, name := range Names() {
		p, err := Prompt(name)
		if err != nil {
			t.Fatalf("Prompt(%q): %v", name, err)
		}
		loaded[name] = p
	}
	if len(loaded) != 13 {
		t.Fatalf("%d prompts loaded, want 13", len(loaded))
	}
	dir := filepath.Join("testdata", "golden")
	if *update {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, got := range loaded {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(dir, name+".md")
			if *update {
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v (run go test ./internal/roles -update)", err)
			}
			if got != string(want) {
				t.Errorf("the %s prompt differs from %s (run go test ./internal/roles -update and review the diff)", name, path)
			}
		})
	}
}

// has reports whether p holds want, ignoring how the prompt wraps its lines.
func has(p, want string) bool {
	return strings.Contains(strings.Join(strings.Fields(p), " "), want)
}

func prompts(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	if len(Names()) == 0 {
		t.Fatal("Names() is empty, so no prompt would be checked")
	}
	for _, name := range Names() {
		p, err := Prompt(name)
		if err != nil {
			t.Fatalf("Prompt(%q): %v", name, err)
		}
		out[name] = p
	}
	return out
}

// recordedVersion reads the version from a recorded first line of a slicer
// contract command ("Contract: relay v7").
func recordedVersion(t *testing.T, file string) int {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "roles", file))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`^Contract: relay v(\d+)\n$`).FindStringSubmatch(string(data))
	if m == nil {
		t.Fatalf("%s: first line %q is not \"Contract: relay vN\"", file, data)
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestNames(t *testing.T) {
	want := []string{"implementer", "reviewer", "gate", "architect", "ui", "spec-check", "lead", "part", "spec-draft"}
	if got := Names(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Names() = %v, want %v", got, want)
	}
}

// Names hands out a copy, so a caller cannot reorder the package's list.
func TestNamesIsACopy(t *testing.T) {
	names := Names()
	if len(names) == 0 {
		t.Fatal("Names() is empty")
	}
	names[0] = "changed"
	if got := Names()[0]; got != "implementer" {
		t.Fatalf("Names()[0] = %q after a caller changed its copy", got)
	}
}

func TestPromptUnknownName(t *testing.T) {
	for _, name := range []string{"orchestrator", "", "../roles", "implementer.md"} {
		p, err := Prompt(name)
		if err == nil {
			t.Fatalf("Prompt(%q) returned no error", name)
		}
		if p != "" {
			t.Errorf("Prompt(%q) returned text with its error", name)
		}
		if !strings.HasPrefix(err.Error(), "unknown role ") {
			t.Errorf("Prompt(%q) error %q does not start with \"unknown role \"", name, err)
		}
		if !strings.Contains(err.Error(), strconv.Quote(name)) {
			t.Errorf("Prompt(%q) error %q does not name it", name, err)
		}
	}
}

// The local system prompt is embedded and short (S364, *proposed*): it
// replaces Claude Code's default system prompt, whose size is the point.
func TestLocalSystemPromptIsEmbeddedAndShort(t *testing.T) {
	p := LocalSystemPrompt()
	if strings.TrimSpace(p) == "" {
		t.Fatal("the local system prompt is empty")
	}
	if n := utf8.RuneCountInString(p); n >= 2000 {
		t.Fatalf("the local system prompt has %d characters, want under 2,000", n)
	}
	if _, err := Prompt("local-system"); err == nil {
		t.Error("local-system is not a role, but Prompt returned it")
	}
}

// The carve prompt (S359, *proposed*) is the spec check row's task when a local
// implementer's slice above size S is cut into slivers. It is no role of its
// own: ork's engine briefs it as the spec-check role.
func TestCarvePromptCutsASliceIntoSliversReadOnly(t *testing.T) {
	p := CarvePrompt()
	first, _, _ := strings.Cut(p, "\n")
	if first != "Role: carve. Contract: relay v13" {
		t.Errorf("first line %q", first)
	}
	for _, want := range []string{
		"You are read-only", "## Slivers", "### N. Title", "`Files:`", "`Failing tests:`", "`Check:`",
		"one or two files", "size S and effort 1", "relay rule u6", "## Owner needed", "{{report_path}}", "{{temp_dir}}", "{{slice_id}}", "{{worktree}}",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("the carve prompt does not say %q", want)
		}
	}
	for _, bad := range []string{"## Slice ID", "`Ready`", "Question:"} {
		if strings.Contains(p, bad) {
			t.Errorf("the carve prompt holds the spec check's %q", bad)
		}
	}
	for i, r := range p {
		if r > 127 {
			t.Fatalf("the carve prompt holds a non-ASCII character at %d", i)
		}
	}
	if _, err := Prompt("carve"); err == nil {
		t.Error("carve is not a role, but Prompt returned it")
	}
}

// The embedded prompts are exactly the named roles, one file each, plus the
// local system prompt, the carve prompt, the help prompt (S1921), and the local
// implementer prompt (S1245, *proposed*).
func TestEmbeddedFilesMatchNames(t *testing.T) {
	entries, err := promptFS.ReadDir("prompts")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range entries {
		got = append(got, strings.TrimSuffix(e.Name(), ".md"))
	}
	want := append(append(append([]string(nil), Names()...), "local-system", "carve", "help"), "implementer-local")
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("embedded prompt files %v, want %v", got, want)
	}
}

func TestContractVersion(t *testing.T) {
	if ContractVersion != 13 {
		t.Fatalf("ContractVersion = %d, want 13", ContractVersion)
	}
	for _, f := range []string{"relay-first-line.txt", "relay-orchestrator-first-line.txt"} {
		if got := recordedVersion(t, f); got != ContractVersion {
			t.Errorf("%s records v%d, want v%d", f, got, ContractVersion)
		}
	}
}

func TestEveryRoleShowsTheOwnerNeededHeadingLiterally(t *testing.T) {
	numbered := regexp.MustCompile(`(?m)^\s*(?:[0-9]+\.\s*)?## [0-9]+\.`)
	for name, p := range prompts(t) {
		t.Run(name, func(t *testing.T) {
			if !strings.Contains(p, "\n## Owner needed\n") {
				t.Error("missing literal standalone Owner needed heading")
			}
			if numbered.MatchString(p) {
				t.Error("prompt contains a numbered heading")
			}
		})
	}
}

func TestAcceptedAdjContractsIsOne(t *testing.T) {
	if got := AcceptedAdjContracts(); !reflect.DeepEqual(got, []int{1}) {
		t.Fatalf("AcceptedAdjContracts() = %v, want [1]", got)
	}
	got := AcceptedAdjContracts()
	got[0] = 99
	if again := AcceptedAdjContracts(); again[0] != 1 {
		t.Fatalf("AcceptedAdjContracts hands out its own slice: %v", again)
	}
	if AdjContractAccepted(2) {
		t.Fatal("AdjContractAccepted(2) = true, want false")
	}
	if !AdjContractAccepted(1) {
		t.Fatal("AdjContractAccepted(1) = false")
	}
	if AcceptedAdjContractsPhrase() != "adj-json v1" {
		t.Fatalf("phrase %q", AcceptedAdjContractsPhrase())
	}
}

func TestAcceptedContractsAreV12AndV13(t *testing.T) {
	if got := AcceptedContracts(); !reflect.DeepEqual(got, []int{12, 13}) {
		t.Fatalf("AcceptedContracts() = %v, want [12 13]", got)
	}
	got := AcceptedContracts()
	got[0] = 99
	if again := AcceptedContracts(); again[0] != 12 {
		t.Fatalf("AcceptedContracts hands out its own slice: %v", again)
	}
	if !ContractAccepted(ContractVersion) {
		t.Errorf("the prompts' own version v%d is not accepted", ContractVersion)
	}
}

func TestPromptsFirstLineNamesTheirContract(t *testing.T) {
	if ContractVersion != 13 {
		t.Errorf("ContractVersion = %d, want 13", ContractVersion)
	}
	for name, p := range prompts(t) {
		first, _, _ := strings.Cut(p, "\n")
		if want := "Role: " + name + ". Contract: relay v13"; first != want {
			t.Errorf("%s: first line %q, want %q", name, first, want)
		}
	}
}

func TestCheckContractLine(t *testing.T) {
	for _, v := range []int{7, 8, 9, 10, 11, 12, 13} {
		got, err := CheckContractLine(fmt.Sprintf("Contract: relay v%d", v))
		if got != v || (err == nil) != (v == 12 || v == 13) {
			t.Errorf("v%d: %d, %v", v, got, err)
		}
		if err != nil && !strings.Contains(err.Error(), "relay v12 or v13 and slicer prints v"+strconv.Itoa(v)) {
			t.Errorf("v%d: message %q does not name the set {12, 13}", v, err)
		}
	}
	for _, bad := range []string{"", "something else", "Contract: relay v", "Contract: relay v12 extra"} {
		if v, err := CheckContractLine(bad); err == nil || v != 0 {
			t.Errorf("%q: %d, %v", bad, v, err)
		}
	}
}

// The check is set membership, not an exact pin and not a minimum.
func TestCheckContractLineAcceptsEveryVersionInTheSet(t *testing.T) {
	saved := acceptedContracts
	defer func() { acceptedContracts = saved }()
	acceptedContracts = []int{7, 9}
	for v, wantOK := range map[int]bool{6: false, 7: true, 8: false, 9: true, 10: false} {
		got, err := CheckContractLine(fmt.Sprintf("Contract: relay v%d", v))
		if (err == nil) != wantOK || got != v {
			t.Errorf("v%d: %d, %v (accepted %v)", v, got, err, wantOK)
		}
	}
}

func TestFirstLineNamesRoleAndContract(t *testing.T) {
	recorded := ContractVersion
	for name, p := range prompts(t) {
		first, _, _ := strings.Cut(p, "\n")
		want := fmt.Sprintf("Role: %s. Contract: relay v%d", name, recorded)
		if first != want {
			t.Errorf("%s: first line %q, want %q", name, first, want)
		}
	}
}

func TestNoClaudeCodeOnlyMechanics(t *testing.T) {
	// Bash is a tool name of one harness; the prompts say "the shell".
	re := regexp.MustCompile(`(?i)Agent tool|SendMessage|subagent|TodoWrite|\bBash\b`)
	for name, p := range prompts(t) {
		if m := re.FindString(p); m != "" {
			t.Errorf("%s mentions %q", name, m)
		}
	}
}

func TestPlaceholders(t *testing.T) {
	known := map[string]bool{}
	for _, k := range knownPlaceholders {
		known[k] = true
	}
	re := regexp.MustCompile(`\{\{([^{}]*)\}\}`)
	for name, p := range prompts(t) {
		for _, want := range []string{"{{report_path}}", "{{temp_dir}}"} {
			if !has(p, want) {
				t.Errorf("%s does not name %s", name, want)
			}
		}
		for _, m := range re.FindAllStringSubmatch(p, -1) {
			if !known[m[1]] {
				t.Errorf("%s holds unknown placeholder %s", name, m[0])
			}
		}
		if strings.Count(p, "{{") != strings.Count(p, "}}") {
			t.Errorf("%s has unbalanced placeholder braces", name)
		}
	}
}

// roles.go lists every placeholder in the comment at its top.
func TestPlaceholdersListedInRolesGo(t *testing.T) {
	src, err := os.ReadFile("roles.go")
	if err != nil {
		t.Fatal(err)
	}
	head, _, _ := strings.Cut(string(src), "package roles")
	for _, k := range knownPlaceholders {
		if !strings.Contains(head, "{{"+k+"}}") {
			t.Errorf("roles.go top comment does not list {{%s}}", k)
		}
	}
}

// runLinesHoldNoPipe reports each line of text that holds -run and a pipe.
func runLinesHoldNoPipe(t *testing.T, name, text string) {
	t.Helper()
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "-run") && strings.Contains(line, "|") {
			t.Errorf("%s has a -run line with a pipe: %s", name, line)
		}
	}
}

// S554 (adj 560): a reviewer that may write its temp directory (S510) can run a
// probe test through go test -overlay without touching the tree.
func TestReviewerPromptCarriesTheProbeRecipe(t *testing.T) {
	p := prompts(t)["reviewer"]
	for _, want := range []string{
		"## Probe tests",
		"-overlay",
		"probe test file",
		// The closing braces are spaced: TestPlaceholders counts "}}" as a placeholder end.
		`{"Replace": {"{{worktree}}/PKGDIR/probe_test.go": "{{temp_dir}}/probe_test.go"} }`,
		"only when the brief says you may write your temp directory",
		"## Base overlays",
		"## Go module imports",
	} {
		if !has(p, want) {
			t.Errorf("reviewer prompt lacks %q", want)
		}
	}
	command := "go -C {{worktree}} test -overlay {{temp_dir}}/overlay.json -run TestProbe ./PKGDIR"
	if n := strings.Count(p, command); n != 1 {
		t.Errorf("reviewer prompt holds the plain overlay command %d times, want 1", n)
	}
	for i, r := range p {
		if r > 127 {
			t.Fatalf("reviewer prompt holds a non-ASCII character at %d", i)
		}
	}
	known := map[string]bool{}
	for _, k := range knownPlaceholders {
		known[k] = true
	}
	for _, m := range regexp.MustCompile(`\{\{([^{}]*)\}\}`).FindAllStringSubmatch(p, -1) {
		if !known[m[1]] {
			t.Errorf("reviewer prompt holds unknown placeholder %s", m[0])
		}
	}
}

// S1807: a .NET slice has no overlay, so the reviewer runs one dotnet test by name
// with the build-server and node-reuse settings, and says they are unverified.
func TestReviewerPromptCarriesTheDotnetProbe(t *testing.T) {
	p := prompts(t)["reviewer"]
	for _, want := range []string{
		`--no-build --filter "FullyQualifiedName~NAME"`,
		"DOTNET_CLI_USE_MSBUILD_SERVER=0",
		"-nodeReuse:false",
		"SocketException (13)",
	} {
		if !has(p, want) {
			t.Errorf("reviewer prompt lacks %q", want)
		}
	}
}

func TestGatePromptPointsAtBaseOverlays(t *testing.T) {
	p := prompts(t)["gate"]
	for _, want := range []string{"## Base overlays", "one changed Go file reverted to the base", "as a plain command", "ork wrote those overlay files for this round"} {
		if !has(p, want) {
			t.Errorf("gate prompt lacks %q", want)
		}
	}
	for _, line := range strings.Split(p, "\n") {
		if strings.Contains(line, "-run") && strings.Contains(line, "|") {
			t.Errorf("gate prompt joins test names: %s", line)
		}
	}
	for i, r := range p {
		if r > 127 {
			t.Errorf("gate prompt holds a non-ASCII character at %d", i)
		}
	}
	for _, word := range []string{"severity", "medium"} {
		if strings.Contains(strings.ToLower(p), word) {
			t.Errorf("gate prompt contains %q", word)
		}
	}
}

// The UI pass is ork's own text (roles.prompts, adj 165): it names what it
// checks, takes no plugin skill, and gives no verdict.
func TestUIPrompt(t *testing.T) {
	p := prompts(t)["ui"]
	for _, want := range []string{
		"80x24",
		"ASCII and mono",
		"Clipping",
		"Key hints",
		"You give no verdict: the gate decides.",
		"(A) Defects the owner would see",
		"(B) Key hints and interaction",
		"(C) Notes for later",
		"(D) Doc accuracy",
		"UI design doc",
		"CONFIRMED",
		"PLAUSIBLE",
	} {
		if !has(p, want) {
			t.Errorf("ui does not say %q", want)
		}
	}
	// Vendor-neutral: no plugin skill and no harness's tool names.
	for _, bad := range []string{"frontend-design", "skill", "Skill", "VERDICT"} {
		if strings.Contains(p, bad) {
			t.Errorf("ui prompt mentions %q", bad)
		}
	}
	if !ascii(p) {
		t.Error("ui prompt holds a non-ASCII character")
	}
}

func ascii(s string) bool {
	for _, r := range s {
		if r > 127 {
			return false
		}
	}
	return true
}

// The spec check is ork's own role (roles.spec-check, adj 164): one read-only
// pass over a batch of slices, with a ready or structured questions answer
// for each.
func TestSpecCheckPrompt(t *testing.T) {
	p := prompts(t)["spec-check"]
	for _, want := range []string{
		"## Slice S10",
		"`Ready`",
		"Question: Which store holds the cache index?",
		"one section for each slice in your brief",
		"the whole batch in one pass",
		"Put a blank line between the blocks of one slice",
		"A decision the owner recorded is settled",
		"Before inventing a decision key, use `adj check TEXT` to look up decisions by topic and reuse an existing key for the same topic.",
		"Never use `adj find`.",
		"A gap you can close by reading the code is not a question",
	} {
		if !has(p, want) {
			t.Errorf("spec-check does not say %q", want)
		}
	}
	for _, bad := range []string{"VERDICT", "[owner]", "[fix]"} {
		if strings.Contains(p, bad) {
			t.Errorf("spec-check prompt mentions %q", bad)
		}
	}
	if !ascii(p) {
		t.Error("spec-check prompt holds a non-ASCII character")
	}
}

func TestSpecCheckPromptJudgesNotesRecordedAfterTheSpec(t *testing.T) {
	p := prompts(t)["spec-check"]
	for _, want := range []string{
		"Notes recorded after the spec", "read each listed note against the slice's Implement and Failing tests, and its Files and Check",
		"contradict, or do not carry out", "Ask one question for the slice, with exactly two options",
		"`follow the note`", "`follow the spec`", "Omit the Decision key line for this question",
		"Ask nothing for a note that does not conflict",
	} {
		t.Run(want, func(t *testing.T) {
			if !has(p, want) {
				t.Errorf("spec-check does not say %q", want)
			}
		})
	}
	if !ascii(p) {
		t.Error("spec-check prompt holds a non-ASCII character")
	}
}

// The carve round gets no write grant (adj 1239), and ork saves its report from
// the final message, so its prompt says it may write no file. The spec check and
// spec draft may write scratch files under their temp dir (adj 1390, adj 1391).
func TestSpecRoundPromptsClaimNoScratchWrites(t *testing.T) {
	all := prompts(t)
	t.Run("carve", func(t *testing.T) {
		text := CarvePrompt()
		if !has(text, "You may write no file: ork saves your report from your final message.") {
			t.Error("carve does not say it may write no file")
		}
		for _, bad := range []string{"scratch files", "The only files you may write"} {
			if has(text, bad) {
				t.Errorf("carve prompt says %q", bad)
			}
		}
	})
	for _, name := range []string{"spec-check", "spec-draft"} {
		t.Run(name, func(t *testing.T) {
			text := all[name]
			if has(text, "You may write no file") {
				t.Errorf("%s still says it may write no file", name)
			}
			if !has(text, "The only files you may write are scratch files in {{temp_dir}}") {
				t.Errorf("%s does not say its only writes are scratch files in its temp dir", name)
			}
		})
	}
}

// The spec draft is ork's own read-only role (S179, scope.spec-drafting): it
// proposes the text of a slice's spec sections and ork writes nothing until the
// owner approves each one.
func TestSpecDraftPrompt(t *testing.T) {
	p := prompts(t)["spec-draft"]
	for _, want := range []string{
		"## Section Why",
		"## Section Files",
		"## Section Failing tests",
		"## Section Implement",
		"## Section Check",
		"A section you leave as it is has the single word `unchanged` under its heading",
		"You may draft every section from the title alone",
		"Trace each failing test to the file that must change",
		"Every path under `Files` must exist in the checkout, or the line says `(new)`",
		"Use no level-two heading inside a section",
		"ork writes nothing until the owner approves each section",
		"Before inventing a decision key, use `adj check TEXT` to look up decisions by topic and reuse an existing key for the same topic.",
		"Never use `adj find`.",
	} {
		if !has(p, want) {
			t.Errorf("spec-draft does not say %q", want)
		}
	}
	for _, bad := range []string{"VERDICT", "[owner]", "[fix]", "## Slice S10"} {
		if strings.Contains(p, bad) {
			t.Errorf("spec-draft prompt mentions %q", bad)
		}
	}
	if !ascii(p) {
		t.Error("spec-draft prompt holds a non-ASCII character")
	}
}

func TestSpecDraftPromptAsksForTheAddedRolesLine(t *testing.T) {
	p := prompts(t)["spec-draft"]
	for _, want := range []string{
		"Added roles:",
		"role constant in backticks",
		"double-quoted fragment of the sentence",
	} {
		if !has(p, want) {
			t.Errorf("spec-draft does not say %q", want)
		}
	}
	if !ascii(p) {
		t.Error("spec-draft prompt holds a non-ASCII character")
	}
}

// S730 (adj 759, draft.answer-fold): a redraft after the owner answered gets
// an Owner answers section in its brief; the prompt says how to use it.
func TestSpecDraftPromptTellsTheRoleHowToUseOwnerAnswers(t *testing.T) {
	p := prompts(t)["spec-draft"]
	for _, want := range []string{
		"An `Owner answers` section in the brief holds decisions the owner has settled",
		"Do not reopen them",
		"Write every section to follow them",
		"cite the chosen option and `adj N` where the choice matters",
		"Write no \"see Owner needed\" text",
		"In `## Owner needed` list only the questions that are still open, or write `none`",
	} {
		if !has(p, want) {
			t.Errorf("spec-draft does not say %q", want)
		}
	}
	if !ascii(p) {
		t.Error("spec-draft prompt holds a non-ASCII character")
	}
}

// S2227 (adj 1485, adj 1490, draft.answer-apply): the draft writes each open
// question's part as if its recommended option were chosen, and marks each place
// that depends on it with `{adj #N}`.
func TestSpecDraftPromptSaysHowToMarkQuestions(t *testing.T) {
	p := prompts(t)["spec-draft"]
	for _, want := range []string{
		"write that part as if its recommended option were chosen",
		"`{adj #N}` at each place in the sections that depends on it",
		"Write no token for a choice already decided",
	} {
		if !has(p, want) {
			t.Errorf("spec-draft does not say %q", want)
		}
	}
	if !ascii(p) {
		t.Error("spec-draft prompt holds a non-ASCII character")
	}
}

// S571: the spec draft writes each focused test command in Check as one
// command per test, never a -run pattern that joins names.
func TestSpecDraftPromptSaysOneTestPerCommand(t *testing.T) {
	p := prompts(t)["spec-draft"]
	for _, want := range []string{
		"Write each focused test command in **Check** as `go -C DIR test -run NAME PKG`, one command for each test",
		"Never write a `-run` pattern that joins names",
	} {
		if !has(p, want) {
			t.Errorf("spec-draft does not say %q", want)
		}
	}
	runLinesHoldNoPipe(t, "spec-draft prompt", p)
	if !ascii(p) {
		t.Error("spec-draft prompt holds a non-ASCII character")
	}
}

// S718: the spec draft writes Check in the shape the Check lint accepts: a
// plain-prose acceptance line, one backticked runnable command per entry,
// worktree-relative paths and the project's closing commands.
func TestSpecDraftPromptSaysHowToWriteCheck(t *testing.T) {
	p := prompts(t)["spec-draft"]
	for _, want := range []string{
		"Open **Check** with one plain-prose acceptance line that has no backticks",
		"The acceptance line names no command, with or without backticks",
		"Put each command in backticks as its own list item",
		"Join no two commands in one entry",
		"Put nothing in backticks that is not a runnable command",
		"Write a path relative to the worktree, or `DIR` for the worktree itself; never an absolute path",
		"End **Check** with the project's own closing commands from its `AGENTS.md`, one entry each",
		"- `go vet ./...`",
		"- `gofmt -l .` prints nothing",
		"- `slicer check`",
		"- `adj lint`",
	} {
		if !has(p, want) {
			t.Errorf("spec-draft does not say %q", want)
		}
	}
	runLinesHoldNoPipe(t, "spec-draft prompt", p)
	if !ascii(p) {
		t.Error("spec-draft prompt holds a non-ASCII character")
	}
}

// S2232: the spec draft asks for concrete input and expected output cases in
// Failing tests when a slice changes behaviour that has both.
func TestSpecDraftPromptAsksForExamples(t *testing.T) {
	p := prompts(t)["spec-draft"]
	for _, want := range []string{
		"When the slice changes behaviour that has an input and an output, **Failing tests** also gives a few concrete cases, each with its input and its expected output, including the edge case most likely to be misread.",
		"A slice with no such behaviour needs none.",
		"Each example agrees with the rules in Why and Implement.",
		"Write the cases as indented lines under the entry of the test that checks them, never in **Check**.",
		"A path in an example is relative.",
		"When a case needs a path that starts with `/` or `../`, give it a first name that does not exist, such as `/nonexistent/x` or `../x`, alone in its own backticked span, so the cited-path check and the absolute-path check pass it.",
	} {
		if !has(p, want) {
			t.Errorf("spec-draft does not say %q", want)
		}
	}
	if !ascii(p) {
		t.Error("spec-draft prompt holds a non-ASCII character")
	}
}

// S1160 (adj 1283, review.checkout-coverage): a Check that compares against an
// external checkout prints how many files the checkout holds and how many its
// test touches. The spec prompts require the line and the reviewer reports it.
func TestPromptsNameTheCheckoutCoverageLine(t *testing.T) {
	all := prompts(t)
	for _, c := range []struct {
		name  string
		wants []string
	}{
		{"spec-draft", []string{
			"touches N of M files",
			"N is how many of that checkout's files the test reads",
			"M is how many files of the compared kind the checkout holds, in all its folders, counted apart from the test's own glob",
			"counted apart from the test's own glob",
		}},
		{"spec-check", []string{
			"touches N of M files",
			"a gap you close yourself: write a `Finding:` line that adds the print to the test",
			"It asks no owner question",
			"M is how many files of the compared kind the checkout holds, in all its folders, counted apart from the test's own glob",
		}},
		{"reviewer", []string{
			"report its `touches N of M files` line as one untagged commentary line under section (C)",
			"touches unknown: CHECK",
			"When neither shows it",
			"Do not count the files yourself",
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, want := range c.wants {
				if !has(all[c.name], want) {
					t.Errorf("%s does not say %q", c.name, want)
				}
			}
		})
	}
}

func TestAcceptedContractsPhrase(t *testing.T) {
	for _, tc := range []struct {
		versions []int
		want     string
	}{{[]int{11}, "v11"}, {[]int{11, 12}, "v11 or v12"}, {[]int{11, 12, 13}, "v11, v12 or v13"}} {
		if got := ContractsPhrase(tc.versions); got != tc.want {
			t.Errorf("ContractsPhrase(%v) = %q, want %q", tc.versions, got, tc.want)
		}
	}
	if got := ContractsPhrase(nil); got != "" {
		t.Errorf("ContractsPhrase(nil) = %q, want empty", got)
	}
	if got := AcceptedContractsPhrase(); got != "v12 or v13" {
		t.Errorf("accepted phrase: %q", got)
	}
	if _, err := CheckContractLine("Contract: relay v9"); err == nil || err.Error() != "ork accepts relay v12 or v13 and slicer prints v9" {
		t.Errorf("contract error: %v", err)
	}
}

func TestCheckContractLineAcceptsV13(t *testing.T) {
	v, err := CheckContractLine("Contract: relay v13")
	if v != 13 || err != nil {
		t.Fatalf("v13: %d, %v", v, err)
	}
	for _, v := range []int{11, 14} {
		got, err := CheckContractLine(fmt.Sprintf("Contract: relay v%d", v))
		if got != v || err == nil || !strings.Contains(err.Error(), "v12 or v13") {
			t.Errorf("v%d: %d, %v", v, got, err)
		}
	}
}

func TestCheckContractLineRefusesV11(t *testing.T) {
	v, err := CheckContractLine("Contract: relay v11")
	if v != 11 || err == nil || !strings.Contains(err.Error(), "v12 or v13") {
		t.Fatalf("v11: %d, %v", v, err)
	}
}

// The local implementer prompt is at most 5,500 bytes and under half the cloud
// implementer (S1245, *proposed*).
func TestLocalImplementerPromptIsShort(t *testing.T) {
	p, err := LocalImplementerPrompt()
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(p) == "" {
		t.Fatal("the local implementer prompt is empty")
	}
	n := len(p)
	if n > 5500 {
		t.Fatalf("the local implementer prompt has %d bytes, want at most 5,500", n)
	}
	cloud, err := Prompt("implementer")
	if err != nil {
		t.Fatal(err)
	}
	half := len(cloud) / 2
	if n > half {
		t.Fatalf("the local implementer prompt has %d bytes, want at most half of implementer (%d)", n, half)
	}
}

// The local implementer prompt is its own file and is not a role (S1245,
// *proposed*).
func TestLocalImplementerPromptIsItsOwnFile(t *testing.T) {
	p, err := LocalImplementerPrompt()
	if err != nil {
		t.Fatal(err)
	}
	b, err := promptFS.ReadFile("prompts/implementer-local.md")
	if err != nil {
		t.Fatal("reading prompts/implementer-local.md:", err)
	}
	if string(b) != p {
		t.Fatal("LocalImplementerPrompt does not equal the embedded file")
	}
	if _, err := Prompt("implementer-local"); err == nil {
		t.Error("implementer-local is not a role, but Prompt returned it")
	}
}
