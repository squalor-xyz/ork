// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Limits of the failure excerpt (S239). Every number is a cap on how much one
// kind of failure may take, so that one noisy test does not push out the rest.
const (
	excerptLimit     = 8000 // the bytes of excerpt a fix-round brief carries
	excerptLineBytes = 400  // a longer line is cut at a rune boundary and ends in "..."
	excerptTestLines = 20   // lines kept under one `--- FAIL:` line
	excerptPanicRest = 5    // lines kept after a `panic: ` line
	excerptRaceLines = 25   // lines of one `WARNING: DATA RACE` block, the first included
)

// buildError matches the file:line:column lines of a Go build or vet error.
var buildError = regexp.MustCompile(`^\S+\.go:\d+:\d+: \S`)

// excerptLine is a kept line, the test it belongs to (-1 for none) and
// whether it is that test's `--- FAIL:` line.
type excerptLine struct {
	text   string
	test   int
	header bool
}

// FailureExcerpt picks the failing tests out of the output of `go test`: the
// `--- FAIL:` lines with the lines under them, the package FAIL lines, a panic
// with the lines after it, a data race report, and build errors. It returns
// the lines in output order, cut to at most limit bytes on a whole line, with a
// last line "[N more failing tests not shown]" when whole tests did not fit.
// tests holds every `--- FAIL:` name, in order and without repeats, shown or
// not. Output with no failing test, panic, race or build error gives "" and
// nil, so a brief for another tool's output stays as it was.
func FailureExcerpt(output string, limit int) (excerpt string, tests []string) {
	var lines []excerptLine
	index := map[string]int{}
	found := false
	keep := func(text string, test int) {
		lines = append(lines, excerptLine{text: cutLine(text), test: test})
	}
	// go test -v prints a test's log lines after its `=== RUN` line and
	// before its `--- FAIL:` line. They wait here, by test name, the last
	// excerptTestLines of them, until the result line says whether to keep them.
	pending := map[string][]string{}
	current := "" // the test the lines now belong to, from the last `=== RUN|CONT|NAME` line

	ctxIndent, ctxLeft, ctxTest := 0, 0, -1 // lines under the last `--- FAIL:` line
	panicLeft := 0                          // lines still to keep after a panic
	raceLeft := 0                           // lines still to keep of a race block
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSuffix(line, "\r")
		trimmed := strings.TrimLeft(line, " \t")
		indent := len(line) - len(trimmed)
		if verb, name, ok := runLine(trimmed); ok {
			current = name
			if verb == "RUN" {
				delete(pending, name)
			}
			if ctxLeft > 0 && indent <= ctxIndent {
				ctxLeft = 0
			}
			continue
		}
		for _, verb := range []string{"--- PASS: ", "--- SKIP: "} {
			if name, ok := strings.CutPrefix(trimmed, verb); ok {
				name, _, _ = strings.Cut(name, " ")
				delete(pending, name)
			}
		}
		if name, ok := strings.CutPrefix(trimmed, "--- FAIL: "); ok {
			name, _, _ = strings.Cut(name, " ")
			n, seen := index[name]
			if !seen {
				n = len(tests)
				index[name] = n
				tests = append(tests, name)
			}
			found = true
			for _, before := range pending[name] {
				keep(before, n)
			}
			delete(pending, name)
			keep(line, n)
			lines[len(lines)-1].header = true
			ctxIndent, ctxLeft, ctxTest = indent, excerptTestLines, n
			panicLeft, raceLeft = 0, 0
			continue
		}
		if ctxLeft > 0 {
			switch {
			case trimmed == "" || indent <= ctxIndent:
				ctxLeft = 0
			case strings.HasPrefix(trimmed, "--- PASS:") || strings.HasPrefix(trimmed, "--- SKIP:") || strings.HasPrefix(trimmed, "=== "):
				continue
			default:
				keep(line, ctxTest)
				ctxLeft--
				continue
			}
		}
		if raceLeft > 0 {
			if trimmed == "" {
				raceLeft = 0
			} else {
				keep(line, -1)
				raceLeft--
				continue
			}
		}
		if panicLeft > 0 {
			keep(line, -1)
			panicLeft--
			continue
		}
		switch {
		case strings.HasPrefix(line, "panic: "):
			found = true
			keep(line, -1)
			panicLeft = excerptPanicRest
		case strings.Contains(line, "WARNING: DATA RACE"):
			found = true
			keep(line, -1)
			raceLeft = excerptRaceLines - 1
		case line == "FAIL" || strings.HasPrefix(line, "FAIL\t"):
			keep(line, -1)
		case strings.HasPrefix(line, "# "):
			keep(line, -1)
		case buildError.MatchString(line):
			found = true
			keep(line, -1)
		case indent > 0 && trimmed != "" && current != "":
			buf := append(pending[current], line)
			if len(buf) > excerptTestLines {
				buf = buf[len(buf)-excerptTestLines:]
			}
			pending[current] = buf
		}
	}
	if !found {
		return "", nil
	}
	return assembleExcerpt(lines, len(tests), limit), tests
}

// assembleExcerpt joins the lines that fit in limit bytes and, when whole
// tests were left out, ends with the count of them.
func assembleExcerpt(lines []excerptLine, total, limit int) string {
	join := func(budget int) (string, map[int]bool) {
		var b strings.Builder
		shown := map[int]bool{}
		for _, l := range lines {
			add := len(l.text)
			if b.Len() > 0 {
				add++
			}
			if b.Len()+add > budget {
				break
			}
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(l.text)
			if l.header {
				shown[l.test] = true
			}
		}
		return b.String(), shown
	}
	text, shown := join(limit)
	if len(shown) == total {
		return text
	}
	// Whole tests are missing: take room for the count and join again.
	footer := func(n int) string { return fmt.Sprintf("[%d more failing tests not shown]", n) }
	text, shown = join(limit - len(footer(total)) - 1)
	if missing := total - len(shown); missing > 0 {
		if text != "" {
			text += "\n"
		}
		text += footer(missing)
	}
	return text
}

// cutLine keeps the first excerptLineBytes bytes of a line, on a rune
// boundary, and marks the cut.
func cutLine(s string) string {
	if len(s) <= excerptLineBytes {
		return s
	}
	n := excerptLineBytes
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "..."
}

// rerunMarker ends the heading line of the second run of the project command,
// or of a landing slice row (S1734), in a check log: "$ COMMAND (run again once:
// the first run failed)".
const rerunMarker = " (run again once: the first run failed)"

// slicerCheckMarker ends the heading line of the project's slicer_check_command
// in a check log: "$ COMMAND (worktree slicer, ...)" (S1197, adj 979). Its
// output is advisory and ends the log; checkFailureBody cuts the log there.
const slicerCheckMarker = " (worktree slicer, logged for the reviewer; the gate is the installed slicer check above)"

// beforeSlicerCheckOutput returns log without the advisory section of the
// project's slicer_check_command, which starts at its heading line.
func beforeSlicerCheckOutput(log string) string {
	at := strings.Index(log, slicerCheckMarker+"\n")
	if at < 0 {
		return log
	}
	start := strings.LastIndex(log[:at], "\n$ ")
	if start < 0 {
		return log
	}
	return log[:start]
}

// withoutSlicerWarnings returns log with the warnings array of its last
// `slicer check --json` output cut out and a line with their count in its
// place (S1576, *proposed*). The warnings never make the check red, and in a
// log with hundreds of them they push the failure out of the tail a brief
// shows. The JSON is the first JSON value after the heading; text after it is
// kept. A JSON that does not parse (the tail of a long log cuts it) or has no
// warnings array with an entry is left as it is.
func withoutSlicerWarnings(log string) string {
	obj, before, after, found := lastSlicerCheck(log)
	if !found {
		return log
	}
	var warnings []json.RawMessage
	if err := json.Unmarshal(obj["warnings"], &warnings); err != nil || len(warnings) == 0 {
		return log
	}
	delete(obj, "warnings")
	out, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return log
	}
	return before + string(out) + "\n" +
		fmt.Sprintf("(%d slicer check warnings left out; the check log has them)", len(warnings)) +
		after
}

// lastSlicerCheck parses the object of the last `slicer check --json` output in
// log (S1576, S1692). before is the log up to that output and after is the text
// that follows its JSON. found is false when there is no such output or its
// JSON does not parse.
func lastSlicerCheck(log string) (obj map[string]json.RawMessage, before, after string, found bool) {
	const heading = "\n$ slicer check --json\n"
	at := strings.LastIndex(log, heading)
	if at < 0 {
		return nil, "", "", false
	}
	start := at + len(heading)
	rest := log[start:]
	// S1412: the JSON is the first value of rest. Text after it, such as the
	// gofmt lines the check log writes after the output, is not part of it.
	dec := json.NewDecoder(strings.NewReader(rest))
	if err := dec.Decode(&obj); err != nil {
		return nil, "", "", false
	}
	end := int(dec.InputOffset())
	return obj, log[:start], rest[end:], true
}

// slicerCheckForItem reads the last `slicer check --json` output in log for one
// item (S1692, adj 1129). ok is its ok value. own holds the problems, then the
// warnings, whose problemItem is item, compared without case; otherProblems and
// otherWarnings count the rest. found is false when log has no such output.
func slicerCheckForItem(log, item string) (ok bool, own []string, otherProblems, otherWarnings int, found bool) {
	obj, _, _, found := lastSlicerCheck(log)
	if !found {
		return false, nil, 0, 0, false
	}
	// A field that is not what it should be counts as none.
	_ = json.Unmarshal(obj["ok"], &ok)
	var problems, warnings []string
	_ = json.Unmarshal(obj["problems"], &problems)
	_ = json.Unmarshal(obj["warnings"], &warnings)
	isOwn := func(text string) bool {
		got := problemItem(text)
		return got != "" && strings.EqualFold(got, item)
	}
	for _, p := range problems {
		if isOwn(p) {
			own = append(own, p)
		} else {
			otherProblems++
		}
	}
	for _, w := range warnings {
		if isOwn(w) {
			own = append(own, w)
		} else {
			otherWarnings++
		}
	}
	return ok, own, otherProblems, otherWarnings, true
}

// aloneMarker ends the heading line of the focused rerun in a check log:
// "$ COMMAND (run alone: the test failed in both runs)".
const aloneMarker = " (run alone: the test failed in both runs)"

// packageMarker ends the heading line of the whole-package rerun in a check
// log: "$ COMMAND (run alone, whole package: the diff reaches it)" (S746).
const packageMarker = " (run alone, whole package: the diff reaches it)"

// packageFailure is one package whose tests failed in a `go test` run: the
// failing top-level tests, in output order.
type packageFailure struct {
	Package string
	Tests   []string
}

var (
	testNameWord = regexp.MustCompile(`^[A-Za-z0-9_]+$`)
	packageWord  = regexp.MustCompile(`^[A-Za-z0-9._/@+-]+$`)
)

// failedTestsByPackage reads the output of `go test` for the failing top-level
// tests of each package (S701). A `--- FAIL:` line belongs to the next
// `FAIL<TAB>package` line, and a subtest counts as its top-level test, once.
// ok is false when the failure is not only plain test failures: a panic, a
// fatal error, a data race, a build or setup failure, a package that failed
// with no failing test before it, a test name or package that is not a plain
// word, or no failing package at all.
func failedTestsByPackage(output string) (pkgs []packageFailure, ok bool) {
	var pending []string
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimRight(line, "\r")
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "panic: "), strings.HasPrefix(line, "fatal error: "),
			strings.HasPrefix(line, "WARNING: DATA RACE"),
			strings.Contains(line, "[build failed]"), strings.Contains(line, "[setup failed]"):
			return nil, false
		case strings.HasPrefix(trimmed, "--- FAIL: "):
			words := strings.Fields(strings.TrimPrefix(trimmed, "--- FAIL: "))
			if len(words) == 0 {
				return nil, false
			}
			name, _, _ := strings.Cut(words[0], "/")
			if !testNameWord.MatchString(name) {
				return nil, false
			}
			if !slices.Contains(pending, name) {
				pending = append(pending, name)
			}
		case strings.HasPrefix(line, "FAIL\t"):
			words := strings.Fields(line)
			if len(words) < 2 || !packageWord.MatchString(words[1]) || len(pending) == 0 {
				return nil, false
			}
			pkgs = append(pkgs, packageFailure{Package: words[1], Tests: pending})
			pending = nil
		}
	}
	if len(pending) > 0 || len(pkgs) == 0 {
		return nil, false
	}
	return pkgs, true
}

// shellWords are the characters a check command may not hold for the focused
// rerun: its words are read with strings.Fields, so anything the shell would
// read differently makes the command not a plain `go test`.
const shellWords = "\\\"'`$&|;<>(){}[]*?!~#%\n\r"

// focusedCommand is the `go test` command that runs the failing tests of one
// package alone: the flags of cmd, minus -run, -count and -v, then
// -count=1 -run '^(A|B)$' PKG (S701). ok is false when cmd is not a plain
// `go test` of flags that hold their value after `=` or have none, followed by
// package patterns.
func focusedCommand(cmd string, pkg string, tests []string) (string, bool) {
	if len(tests) == 0 {
		return "", false
	}
	for _, name := range tests {
		if !testNameWord.MatchString(name) {
			return "", false
		}
	}
	keep, ok := keptFlags(cmd, pkg)
	if !ok {
		return "", false
	}
	run := strings.Join(tests, "|")
	if len(tests) > 1 {
		run = "(" + run + ")"
	}
	keep = append(keep, "-count=1", "-run", "'^"+run+"$'", pkg)
	return strings.Join(keep, " "), true
}

// packageCommand is the `go test` command that runs one whole package once:
// the flags of cmd, minus -run, -count and -v, then -count=1 PKG (S746). ok is
// false in the cases focusedCommand refuses.
func packageCommand(cmd, pkg string) (string, bool) {
	keep, ok := keptFlags(cmd, pkg)
	if !ok {
		return "", false
	}
	return strings.Join(append(keep, "-count=1", pkg), " "), true
}

// keptFlags reads cmd as focusedCommand and packageCommand do: the words
// "go test" and the flags of cmd except -run, -count and -v. ok is false when
// pkg is not a plain word or cmd is not a plain `go test` of flags that hold
// their value after `=` or have none, followed by package patterns.
func keptFlags(cmd, pkg string) (keep []string, ok bool) {
	if !packageWord.MatchString(pkg) || strings.ContainsAny(cmd, shellWords) {
		return nil, false
	}
	words := strings.Fields(cmd)
	if len(words) < 3 || words[0] != "go" || words[1] != "test" {
		return nil, false
	}
	keep = []string{"go", "test"}
	pattern := false
	for _, w := range words[2:] {
		if !strings.HasPrefix(w, "-") {
			// A word that is not a package pattern is the value of the flag
			// before it, which this reader does not know.
			if w != "." && w != "..." && !strings.Contains(w, "/") {
				return nil, false
			}
			pattern = true
			continue
		}
		if pattern {
			return nil, false
		}
		name, _, _ := strings.Cut(strings.TrimLeft(w, "-"), "=")
		switch strings.TrimPrefix(name, "test.") {
		case "args":
			return nil, false
		case "run", "count", "v":
			continue
		}
		keep = append(keep, w)
	}
	if !pattern {
		return nil, false
	}
	return keep, true
}

// checkLogOutput is one project run's output as the check log keeps it: the
// last 30000 bytes. The excerpt would not survive that cut when the failure
// came early, so the failing tests of the cut part go ahead of the tail.
func checkLogOutput(output string) string {
	kept := tail(output, 30000)
	if len(output) <= 30000 {
		return kept
	}
	if cut, _ := FailureExcerpt(output[:len(output)-30000], excerptLimit); cut != "" {
		return "[failing tests in the part of the output that was cut]\n" + cut + "\n" + kept
	}
	return kept
}

// splitCheckRuns splits a check log written with a rerun into the first and
// the second run of the project command. The heading is the whole line ork
// writes, "$ COMMAND (run again once: ...)" after a blank line, so that a test
// message that merely mentions the marker does not split the log. two is false
// when the log has no such heading.
func splitCheckRuns(log, cmd string) (first, second string, two bool) {
	heading := "\n\n$ " + cmd + rerunMarker + "\n"
	at := strings.Index(log, heading)
	if at < 0 {
		return log, "", false
	}
	first = log[:at]
	second = log[at+len(heading):]
	if i := aloneHeadingAt(second); i >= 0 {
		second = second[:i]
	}
	if i := strings.Index(second, "\n$ slicer check --json\n"); i >= 0 {
		second = second[:i]
	}
	return first, second, true
}

// aloneHeadingAt is where the heading of the focused rerun, or of the package
// rerun after it (S746), starts in the second run of a log, the blank line
// included: "$ COMMAND (run alone: ...)" after a blank line. It is -1 when the
// log has none. A line that merely mentions the marker is not a heading.
func aloneHeadingAt(s string) int {
	for from := 0; ; {
		i := strings.Index(s[from:], "\n\n$ ")
		if i < 0 {
			return -1
		}
		i += from
		line := s[i+2:]
		if nl := strings.IndexByte(line, '\n'); nl >= 0 {
			line = line[:nl]
		}
		if strings.HasSuffix(line, aloneMarker) || strings.HasSuffix(line, packageMarker) {
			return i
		}
		from = i + 1
	}
}

// failedCheckHead is the "Failed checks:" section that opens a check body
// (S1412): each line of log that names a sub-check the brief must show first,
// a gofmt file, a test name no _test.go file declares, a Check path the
// worktree lacks (S1428), a (new) Files path the worktree lacks (S1558), or
// a Check section naming the slice as a parent with no child filed (S1757).
// It is "" when log has no such line.
func failedCheckHead(log string) string {
	var lines []string
	for _, line := range strings.Split(log, "\n") {
		if strings.HasPrefix(line, "gofmt -l lists ") || strings.HasPrefix(line, "Failing tests names ") || strings.HasPrefix(line, "Check path ") || strings.HasPrefix(line, "Files lists ") || strings.HasPrefix(line, "Check requires child items ") {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "Failed checks:\n" + strings.Join(lines, "\n") + "\n\n"
}

// checkFailureBody is what a fix-round brief shows of a red check log: the
// failed checks named in the log first (S1412), then the failing tests and
// assertion lines, then the end of the log as before.
// A log of a check that ran twice says so, and names the tests that failed in
// the first run only. A log with nothing to pick out is shown as it was.
func checkFailureBody(log, cmd string, attempts int) string {
	// S1197, adj 979: the advisory output of slicer_check_command ends the log
	// and decides nothing, so it is not part of the failure shown.
	log = beforeSlicerCheckOutput(log)
	// S1576, *proposed*: the warnings of `slicer check --json` never make the
	// check red; they only push the failure out of the tail, so the count shows.
	log = withoutSlicerWarnings(log)
	head := failedCheckHead(log)
	src := log
	// Only a check recorded as run twice is split: a log of one run is never
	// read as two, whatever its output says.
	var first, second string
	two := false
	if attempts == 2 {
		first, second, two = splitCheckRuns(log, cmd)
	}
	if two {
		src = second
	}
	excerpt, tests := FailureExcerpt(src, excerptLimit)
	end := "```\n" + tail(log, 30000) + "\n```"
	if excerpt == "" {
		return head + end
	}
	var b strings.Builder
	if two {
		b.WriteString("The check failed in both runs: ork ran it again once before sending this round.\n\n")
		_, firstTests := FailureExcerpt(first, 1<<20)
		inSecond := map[string]bool{}
		for _, name := range tests {
			inSecond[name] = true
		}
		var only []string
		for _, name := range firstTests {
			if !inSecond[name] {
				only = append(only, name)
			}
		}
		if len(only) > 0 {
			fmt.Fprintf(&b, "Failed on the first run only: %s.\n\n", firstOnlyList(only))
		}
	}
	b.WriteString("The failing tests and assertion lines, cut to fit:\n\n```\n" + excerpt + "\n```\n\nThe end of the output:\n\n" + end)
	return head + b.String()
}

// runLine reads a `=== RUN`, `=== CONT` or `=== NAME` line of go test -v and
// returns the verb and the test name.
func runLine(trimmed string) (verb, name string, ok bool) {
	rest, ok := strings.CutPrefix(trimmed, "=== ")
	if !ok {
		return "", "", false
	}
	f := strings.Fields(rest)
	if len(f) < 2 || (f[0] != "RUN" && f[0] != "CONT" && f[0] != "NAME") {
		return "", "", false
	}
	return f[0], f[1], true
}

// firstOnlyLimit is the most test names the "failed on the first run only"
// line names.
const firstOnlyLimit = 20

// firstOnlyList names at most firstOnlyLimit tests, each cut like any excerpt
// line and in backticks (a backtick in a name becomes a quote), and counts the
// rest.
func firstOnlyList(names []string) string {
	var parts []string
	for i, name := range names {
		if i == firstOnlyLimit {
			break
		}
		parts = append(parts, "`"+strings.ReplaceAll(cutLine(name), "`", "'")+"`")
	}
	list := strings.Join(parts, ", ")
	if more := len(names) - len(parts); more > 0 {
		list += fmt.Sprintf(", and %d more", more)
	}
	return list
}
