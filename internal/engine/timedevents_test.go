// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

const (
	timedRebuild = "Timed event: rebuild-wait | opens: MarkRebuildResume internal/daemon/x.go:10 | closes: exitForRebuild internal/daemon/x.go:20"
	timedHold    = "Timed event: hold | opens: startHold internal/daemon/h.go:5 | closes: endHold internal/daemon/h.go:9"
)

func TestTimedEventLinesParse(t *testing.T) {
	report := strings.Join([]string{
		"Diff stat.",
		timedRebuild,
		"- " + timedHold,
		"Tests: 12 passed, 0 failed",
		"Timed events are listed above.",
		"A line that mentions Timed event: hold | opens: a b:1 | closes: c d:2 midway is not one.",
		"",
	}, "\n")
	events, unparsed := parseTimedEvents(report)
	want := []timedEvent{
		{Name: "rebuild-wait", Opens: "MarkRebuildResume internal/daemon/x.go:10", Closes: "exitForRebuild internal/daemon/x.go:20"},
		{Name: "hold", Opens: "startHold internal/daemon/h.go:5", Closes: "endHold internal/daemon/h.go:9"},
	}
	if !reflect.DeepEqual(events, want) {
		t.Errorf("events = %+v, want %+v", events, want)
	}
	if len(unparsed) != 0 {
		t.Errorf("unparsed = %q, want none", unparsed)
	}
	for _, marker := range []string{"* ", "+ ", "1. ", "2) "} {
		events, unparsed := parseTimedEvents(marker + timedRebuild + "\r\n")
		if len(events) != 1 || events[0] != want[0] || len(unparsed) != 0 {
			t.Errorf("marker %q: events = %+v, unparsed = %q", marker, events, unparsed)
		}
	}
	if events, unparsed := parseTimedEvents("Diff stat.\nTests: 1 passed, 0 failed\n"); len(events) != 0 || len(unparsed) != 0 {
		t.Errorf("a report without the lines gave %+v and %q", events, unparsed)
	}
}

func TestTimedEventLinesKeepsUnparsed(t *testing.T) {
	missingCloses := "Timed event: rebuild-wait | opens: MarkRebuildResume internal/daemon/x.go:10"
	missingOpens := "- Timed event: hold | closes: endHold internal/daemon/h.go:9"
	extraBar := "Timed event: wait | opens: a x.go:1 | closes: b x.go:2 | c x.go:3"
	emptyValue := "Timed event: wait | opens: | closes: b x.go:2"
	report := strings.Join([]string{missingCloses, timedHold, missingOpens + "  ", extraBar, emptyValue}, "\n")
	events, unparsed := parseTimedEvents(report)
	if len(events) != 1 || events[0].Name != "hold" {
		t.Errorf("events = %+v, want only hold", events)
	}
	if want := []string{missingCloses, missingOpens, extraBar, emptyValue}; !reflect.DeepEqual(unparsed, want) {
		t.Errorf("unparsed = %q, want %q", unparsed, want)
	}
}

// timedEventsBody returns the body of the brief's Timed events section.
func timedEventsBody(brief string) (string, bool) {
	_, body, found := strings.Cut(brief, "## Timed events\n\n")
	if !found {
		return "", false
	}
	body, _, _ = strings.Cut(body, "\n## ")
	return body, true
}

// timedReport is an implementer report that holds lines before its Owner
// needed section, as ork reads the report.
func timedReport(lines ...string) string {
	return "Diff stat.\n\n" + strings.Join(lines, "\n") + "\n\nTests: 12 passed, 0 failed\n\n## Owner needed\n\nnone\n"
}

// timedEventsHarness runs a reviewer round after an implementer that wrote
// report.
func timedEventsHarness(t *testing.T, report string, diffRoutes ...clitest.Route) *harness {
	t.Helper()
	h := ucsReviewerHarness(t, ucsReviewerFiles, "internal/x/x.go\x00internal/x/x_test.go\x00", func(W string) []clitest.Route {
		for i := range diffRoutes {
			diffRoutes[i].Tool = "git"
			diffRoutes[i].Args = []string{"-C", W, "diff", "--no-color", "--no-ext-diff", "--no-renames", "--unified=0", "base"}
		}
		return append(diffRoutes, ucsXRoutes(W)...)
	})
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role == RoleImplementer && !strings.Contains(req.Brief, "## Finish step") {
			r := defaultResult(req)
			r.Report = report
			return r, nil
		}
		return Result{}, nil
	}
	return h
}

func TestTimedEventsSectionInReviewerBrief(t *testing.T) {
	h := timedEventsHarness(t, timedReport(timedRebuild, "- "+timedHold))
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	body, found := timedEventsBody(baseOverlayReviewer(t, h).Brief)
	if !found {
		t.Fatal("reviewer brief lacks the Timed events section")
	}
	for _, want := range []string{
		"- rebuild-wait: opens in MarkRebuildResume internal/daemon/x.go:10; closes in exitForRebuild internal/daemon/x.go:20",
		"- hold: opens in startHold internal/daemon/h.go:5; closes in endHold internal/daemon/h.go:9",
		"ork did not check",
		"Owner decisions",
		"[fix]",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("Timed events section lacks %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "could not parse") {
		t.Errorf("Timed events section names unparsed lines though every line parsed:\n%s", body)
	}
	for _, req := range h.runner.requests() {
		if req.Role == RoleReviewer {
			continue
		}
		if _, found := timedEventsBody(req.Brief); found {
			t.Errorf("%s brief holds a Timed events section", req.Role)
		}
	}
	if roles := strings.Join(h.runner.roles(), ","); !strings.Contains(roles, "gate") {
		t.Fatalf("no gate ran, so its brief was not checked: %s", roles)
	}
}

func TestTimedEventsSectionAbsentWithoutLines(t *testing.T) {
	h := timedEventsHarness(t, timedReport("Timed events: none were recorded."))
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	if _, found := timedEventsBody(baseOverlayReviewer(t, h).Brief); found {
		t.Error("reviewer brief holds a Timed events section though the report has no Timed event line")
	}
}

func TestTimedEventsSectionListsUnparsedLines(t *testing.T) {
	bad := "Timed event: rebuild-wait | opens: MarkRebuildResume internal/daemon/x.go:10"
	h := timedEventsHarness(t, timedReport(bad, timedHold))
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	body, found := timedEventsBody(baseOverlayReviewer(t, h).Brief)
	if !found {
		t.Fatal("reviewer brief lacks the Timed events section")
	}
	_, after, ok := strings.Cut(body, "could not parse")
	if !ok || !strings.Contains(after, "\n- "+bad) {
		t.Errorf("Timed events section does not list the malformed line under a could-not-parse note:\n%s", body)
	}
	if !strings.Contains(body, "- hold: opens in startHold internal/daemon/h.go:5; closes in endHold internal/daemon/h.go:9") {
		t.Errorf("Timed events section lacks the parsed event:\n%s", body)
	}
}

func TestTimedEventsSectionOnlyUnparsedLines(t *testing.T) {
	bad := "Timed event: only a name"
	h := timedEventsHarness(t, timedReport(bad))
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	body, found := timedEventsBody(baseOverlayReviewer(t, h).Brief)
	if !found || !strings.Contains(body, bad) {
		t.Errorf("a report whose only Timed event line is malformed gave found=%v body:\n%s", found, body)
	}
}

const frictionExplanation = "An added line outside a test file calls OpenFriction. A memory-only wait does not. ork did not check further. This note is advisory and never blocks the run."

func TestDiffOpensFriction(t *testing.T) {
	for _, tc := range []struct {
		name, path, line string
		want             bool
	}{
		{"open", "internal/engine/hold.go", "r.OpenFriction(FrictionRebuildWait, e.d.now())", true},
		{"memory-only", "internal/engine/hold.go", "e.landWait.add(1)", false},
		{"test-file", "internal/engine/hold_test.go", "r.OpenFriction(FrictionRebuildWait, e.d.now())", false},
		{"add", "internal/engine/hold.go", "r.AddFriction(FrictionRebuildWait, e.d.now())", false},
		{"pause", "internal/engine/hold.go", "r.pauseFriction(FrictionRebuildWait, e.d.now())", false},
		{"comment", "internal/engine/hold.go", "// OpenFriction(", true},
		{"split-call", "internal/engine/hold.go", "r.OpenFriction\n+ (FrictionRebuildWait, e.d.now())", false},
		{"removed", "internal/engine/hold.go", "r.OpenFriction(FrictionRebuildWait, e.d.now())", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prefix := "+"
			if tc.name == "removed" {
				prefix = "-"
			}
			lines, _ := decisionDiffLines(decisionDiff(tc.path, prefix+tc.line+"\n"))
			if got := diffOpensFriction(lines); got != tc.want {
				t.Errorf("diffOpensFriction = %v, want %v", got, tc.want)
			}
		})
	}
}

func frictionEventBody(brief string) (string, bool) {
	_, body, found := strings.Cut(brief, "## Friction event\n\n")
	body, _, _ = strings.Cut(body, "\n## ")
	return strings.TrimSpace(body), found
}

func TestReviewerBriefSaysDiffOpensNoFriction(t *testing.T) {
	h := timedEventsHarness(t, timedReport(), clitest.Route{
		Stdout: decisionDiff("internal/engine/hold.go", "+e.landWait.add(1)\n"),
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	body, found := frictionEventBody(baseOverlayReviewer(t, h).Brief)
	if !found || body != "The diff opens no friction event.\n\n"+frictionExplanation {
		t.Errorf("no-friction brief: found=%v body=%q", found, body)
	}
	if _, found := timedEventsBody(baseOverlayReviewer(t, h).Brief); found {
		t.Error("report without timed events gave a Timed events section")
	}
	gateSeen := false
	for _, req := range h.runner.requests() {
		if req.Role == RoleGate {
			gateSeen = true
		}
		if req.Role != RoleReviewer {
			if _, found := frictionEventBody(req.Brief); found {
				t.Errorf("%s brief has a Friction event section", req.Role)
			}
		}
	}
	if !gateSeen {
		t.Fatal("no gate ran, so its brief was not checked")
	}
}

func TestReviewerBriefSaysDiffOpensFriction(t *testing.T) {
	h := timedEventsHarness(t, timedReport(), clitest.Route{
		Stdout: decisionDiff("internal/engine/hold.go", "+r.OpenFriction(FrictionRebuildWait, e.d.now())\n"),
	})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	body, found := frictionEventBody(baseOverlayReviewer(t, h).Brief)
	if !found || body != "The diff opens a friction event.\n\n"+frictionExplanation {
		t.Errorf("friction-opening brief: found=%v body=%q", found, body)
	}
	if _, found := timedEventsBody(baseOverlayReviewer(t, h).Brief); found {
		t.Error("report without timed events gave a Timed events section")
	}
}

func TestReviewerBriefOmitsFrictionEventWhenTimedEventsPresent(t *testing.T) {
	// Only the report changes: the same diff opens friction in both rounds.
	for _, report := range []string{timedReport(), timedReport(timedRebuild)} {
		h := timedEventsHarness(t, report, clitest.Route{
			Stdout: decisionDiff("internal/engine/hold.go", "+r.OpenFriction(FrictionRebuildWait, e.d.now())\n"),
		})
		requireState(t, h.start(), runrec.StateAwaitingApproval)
		brief := baseOverlayReviewer(t, h).Brief
		_, timed := timedEventsBody(brief)
		_, friction := frictionEventBody(brief)
		wantTimed := strings.Contains(report, timedRebuild)
		if timed != wantTimed || friction == wantTimed {
			t.Errorf("report has timed line=%v: Timed events=%v Friction event=%v", wantTimed, timed, friction)
		}
	}
}

func TestReviewerBriefFrictionEventIncomplete(t *testing.T) {
	h := timedEventsHarness(t, timedReport(), clitest.Route{Exit: 1, Stderr: "diff unavailable"})
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	body, found := frictionEventBody(baseOverlayReviewer(t, h).Brief)
	want := "Check incomplete: the branch diff against the base could not be read.\n\nWhether the diff opens a friction event is not known. This note is advisory and never blocks the run."
	if !found || body != want {
		t.Errorf("incomplete friction check: found=%v body=%q", found, body)
	}
}
