// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// depDecided is the decided list the dependency tests read. Record 12 is the
// record the slice cites by number; record 20 is the uncited one that qualifies
// for a slice that depends on S1 and wrote Implement on 2026-12-05.
var depDecided = []adjcli.Record{
	{ID: 12, Key: "changelog.correct-entry", Status: "decided", Title: "Corrections edit the entry", Decision: "Edit the entry in place", Refs: []string{"S1"}, DecidedAt: "2026-12-05"},
	{ID: 20, Key: "storage.one", Status: "decided", Title: "Uncited one", Decision: "Pick A\nsecond line", Refs: []string{"S1"}, DecidedAt: "2026-12-05"},
	{ID: 21, Key: "storage.early", Status: "decided", Title: "Decided the day before", Decision: "Pick B", Refs: []string{"S1"}, DecidedAt: "2026-12-04"},
	{ID: 22, Key: "storage.other", Status: "decided", Title: "Refs another slice", Decision: "Pick C", Refs: []string{"S9"}, DecidedAt: "2026-12-05"},
	{ID: 23, Key: "storage.open", Status: "open", Title: "Still open", Refs: []string{"S1"}, DecidedAt: "2026-12-05"},
}

// depWritten is S2's newest Implement write, on 2026-12-05 (UTC).
var depWritten = map[string]time.Time{"S2": time.Date(2026, 12, 5, 9, 30, 0, 0, time.UTC)}

// depFakes are the two reads of a dependency test. written holds each slice's
// newest Implement write (a slice absent from it has none). writeErr and
// decidedErr make a read fail. The counters show what was read.
type depFakes struct {
	written      map[string]time.Time
	writeErr     map[string]error
	decidedErr   error
	decidedCalls int
	writeCalls   []string
}

func (f *depFakes) reads() SpecDependencyReads {
	return SpecDependencyReads{
		Decided: func() ([]adjcli.Record, error) {
			f.decidedCalls++
			if f.decidedErr != nil {
				return nil, f.decidedErr
			}
			return depDecided, nil
		},
		Written: func(id string) (time.Time, bool, error) {
			f.writeCalls = append(f.writeCalls, id)
			if err := f.writeErr[id]; err != nil {
				return time.Time{}, false, err
			}
			at, ok := f.written[id]
			return at, ok, nil
		},
	}
}

// depSlice is one slice's Detail JSON: its id, its depends_on and one Why section.
func depSlice(t *testing.T, id string, deps []string, why string) []byte {
	t.Helper()
	raw, err := json.Marshal(slicercli.Detail{
		Item:  slicercli.Item{ID: id, Title: "Slice " + id, DependsOn: deps},
		Slice: &slicercli.Spec{ID: id, Title: "Slice " + id, Sections: []slicercli.Section{{Heading: "Why", Body: why}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// depWiringSlice is S10's slicer show object with depends_on, for the harnesses.
func depWiringSlice(t *testing.T, id string, deps []string) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{
		"id": id, "title": "T" + id, "status": "ready", "depends_on": deps,
		"slice": map[string]any{
			"id": id, "title": "T" + id, "boundary": "Stay inside.",
			"sections": []map[string]string{{"heading": "Why", "body": "The slice explains itself."}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// depRoutes answers the reads for slice id in the main checkout P: its Implement
// write on 2026-12-05 and the decided list, where record 20 refs S1.
func depRoutes(P, id string) []clitest.Route {
	return []clitest.Route{
		{Tool: "slicer", Args: []string{"log", "--item", id, "--action", "edit", "--action", "promote", "--limit", "200", "--json", "--lean", "--root", P}, Stdout: `[{"when":"2026-12-05T09:30:00Z","item":"` + id + `","action":"edit","note":"Implement"}]`},
		{Tool: "adj", Args: []string{"list", "--json", "--status", "decided", "--root", P}, Stdout: `{"records":[{"id":20,"key":"storage.one","title":"Uncited one","status":"decided","refs":["S1"],"decided_at":"2026-12-05","decision":"Pick A"}]}`},
	}
}

const depCitedLine = "- adj 12 (key changelog.correct-entry, decided: Edit the entry in place): Corrections edit the entry"

func TestSpecCitedDecisionsDependencyDecisionsLines(t *testing.T) {
	const want = "- S2: adj 20 (key storage.one, decided 2026-12-05: Pick A) refs S1: Uncited one"
	check, show, _, _ := citeKeysFakes(nil)
	fakes := &depFakes{written: depWritten}
	sec := SpecCitedDecisions(depSlice(t, "S2", []string{"S1"}, "See adj 12."), check, show, fakes.reads())
	if sec == nil {
		t.Fatal("no section")
	}
	if n := strings.Count(sec.Body, want); n != 1 {
		t.Fatalf("line %q count %d:\n%s", want, n, sec.Body)
	}
	for _, bad := range []string{"adj 21", "adj 22", "adj 23", "- S2: adj 12"} {
		if strings.Contains(sec.Body, bad) {
			t.Errorf("section lists %q:\n%s", bad, sec.Body)
		}
	}
	// The cited record refs S1 too, but it keeps only its ordinary key line.
	if !strings.Contains(sec.Body, depCitedLine) {
		t.Errorf("cited key line lost:\n%s", sec.Body)
	}
	if n := strings.Count(sec.Body, "refs S1"); n != 1 {
		t.Errorf("refs S1 lines %d, want 1:\n%s", n, sec.Body)
	}
	if n := strings.Count(sec.Body, "Not cited here: each record below refs a slice this spec depends on and was decided on or after the day Implement was last written."); n != 1 {
		t.Errorf("advisory sentence count %d, want 1:\n%s", n, sec.Body)
	}
	if strings.Index(sec.Body, "Not cited here:") > strings.Index(sec.Body, want) {
		t.Errorf("advisory sentence follows its line:\n%s", sec.Body)
	}
	// The sentence is set apart from the cited bullet above it by a blank line.
	if !strings.Contains(sec.Body, depCitedLine+"\n\n"+dependencyDecisionIntro) {
		t.Errorf("advisory sentence is joined to the cited bullet above it:\n%s", sec.Body)
	}

	// A slice that cites nothing still gets the section when one record qualifies.
	check, show, _, _ = citeKeysFakes(nil)
	sec = SpecCitedDecisions(depSlice(t, "S2", []string{"S1"}, "The slice explains itself."), check, show, (&depFakes{written: depWritten}).reads())
	if sec == nil || !strings.Contains(sec.Body, want) {
		t.Fatalf("section lacks the line for a slice that cites nothing: %+v", sec)
	}
}

func TestSpecCitedDecisionsDependencyDecisionsNeedNoRead(t *testing.T) {
	check, show, _, _ := citeKeysFakes(nil)

	// A slice with no depends_on reads neither the log nor the decided list.
	fakes := &depFakes{written: depWritten}
	sec := SpecCitedDecisions(depSlice(t, "S2", nil, "See adj 12."), check, show, fakes.reads())
	if len(fakes.writeCalls) != 0 || fakes.decidedCalls != 0 {
		t.Fatalf("no-dependency slice read log %v, decided %d times", fakes.writeCalls, fakes.decidedCalls)
	}
	if sec == nil || strings.Contains(sec.Body, "Not cited here:") {
		t.Fatalf("no-dependency slice got a dependency line: %+v", sec)
	}

	// A slice with dependencies and no Implement write does not read the decided list.
	fakes = &depFakes{}
	sec = SpecCitedDecisions(depSlice(t, "S2", []string{"S1"}, "See adj 12."), check, show, fakes.reads())
	if len(fakes.writeCalls) != 1 || fakes.decidedCalls != 0 {
		t.Fatalf("no-write slice read log %v, decided %d times", fakes.writeCalls, fakes.decidedCalls)
	}
	if sec == nil || strings.Contains(sec.Body, "Not cited here:") {
		t.Fatalf("no-write slice got a dependency line: %+v", sec)
	}
}

func TestSpecCitedDecisionsDependencyReadFailure(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fakes *depFakes
		want  string
	}{
		{"log", &depFakes{written: depWritten, writeErr: map[string]error{"S2": errors.New("slicer log: down")}}, "Check incomplete: Implement write time of S2 could not be read."},
		{"decided", &depFakes{written: depWritten, decidedErr: errors.New("adj: down")}, "Check incomplete: adj decided records could not be read."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			check, show, _, _ := citeKeysFakes(nil)
			sec := SpecCitedDecisions(depSlice(t, "S2", []string{"S1"}, "See adj 12."), check, show, tc.fakes.reads())
			if sec == nil {
				t.Fatal("no section")
			}
			if n := strings.Count(sec.Body, "Check incomplete:"); n != 1 || !strings.Contains(sec.Body, tc.want) {
				t.Errorf("check-incomplete lines %d, want the one %q:\n%s", n, tc.want, sec.Body)
			}
			if !strings.Contains(sec.Body, depCitedLine) {
				t.Errorf("cited key line lost:\n%s", sec.Body)
			}
			if strings.Contains(sec.Body, "refs S1") {
				t.Errorf("a failed read still listed a line:\n%s", sec.Body)
			}
		})
	}

	// A record whose own cited read failed is not listed as uncited: the section
	// says the cite could not be read, and it does not also list the record as
	// not cited here (S1184, review finding).
	failingCheck := func(string) (string, *adjcli.Record, error) { return "", nil, errors.New("adj: down") }
	failingShow := func(int) (*adjcli.Record, error) { return nil, errors.New("adj: down") }
	// A number cite, a number and key cite, and a key cite, each unreadable.
	for _, text := range []string{"See adj 20 (`storage.one`).", "See adj 20.", "See `storage.one`."} {
		sec := SpecCitedDecisions(depSlice(t, "S2", []string{"S1"}, text), failingCheck, failingShow, (&depFakes{written: depWritten}).reads())
		if sec == nil {
			t.Fatalf("%q: no section", text)
		}
		// adj 12 is uncited here and does qualify, so only record 20 is checked.
		if strings.Contains(sec.Body, "- S2: adj 20 ") {
			t.Errorf("%q: a record whose cited read failed is listed as uncited:\n%s", text, sec.Body)
		}
		if !strings.Contains(sec.Body, "Check incomplete:") {
			t.Errorf("%q: no check-incomplete line:\n%s", text, sec.Body)
		}
	}
}

// TestSpecCitedDecisionsDependencyDecisionsReadOnceInSliceOrder checks that two
// slices with dependencies read the decided list once, and that their lines
// come in slice order (S1184, Implement step 2 and step 3).
func TestSpecCitedDecisionsDependencyDecisionsReadOnceInSliceOrder(t *testing.T) {
	check, show, _, _ := citeKeysFakes(nil)
	fakes := &depFakes{written: map[string]time.Time{"S2": depWritten["S2"], "S3": depWritten["S2"]}}
	sec := SpecCitedDecisions(depSlices(t, depSlice(t, "S3", []string{"S1"}, "Nothing cited."), depSlice(t, "S2", []string{"S1"}, "Nothing cited.")), check, show, fakes.reads())
	if sec == nil {
		t.Fatal("no section")
	}
	if fakes.decidedCalls != 1 {
		t.Fatalf("decided list read %d times, want 1", fakes.decidedCalls)
	}
	first := strings.Index(sec.Body, "- S3: adj 20 ")
	second := strings.Index(sec.Body, "- S2: adj 20 ")
	if first < 0 || second < 0 {
		t.Fatalf("lines for both slices missing:\n%s", sec.Body)
	}
	if first > second {
		t.Errorf("S2 is listed before S3, but the input order is S3 then S2:\n%s", sec.Body)
	}
}

// TestSpecCitedDecisionsDependencyDecisionsLineForm checks the line for a record
// with no key that refs two dependencies: the key part is left out and the
// dependencies are named together, separated by commas.
func TestSpecCitedDecisionsDependencyDecisionsLineForm(t *testing.T) {
	const want = "- S2: adj 30 (decided 2026-12-05: Pick D) refs S1, S3: Two deps"
	decided := []adjcli.Record{{ID: 30, Status: "decided", Title: "Two deps", Decision: "Pick D", Refs: []string{"S3", "S1"}, DecidedAt: "2026-12-05"}}
	check, show, _, _ := citeKeysFakes(nil)
	reads := SpecDependencyReads{
		Decided: func() ([]adjcli.Record, error) { return decided, nil },
		Written: (&depFakes{written: depWritten}).reads().Written,
	}
	sec := SpecCitedDecisions(depSlice(t, "S2", []string{"S1", "S3"}, "Nothing cited."), check, show, reads)
	if sec == nil || !strings.Contains(sec.Body, want) {
		t.Fatalf("section lacks %q: %+v", want, sec)
	}
}

// depSlices is the slice array a spec check brief holds.
func depSlices(t *testing.T, details ...[]byte) []byte {
	t.Helper()
	var parts []string
	for _, d := range details {
		parts = append(parts, string(d))
	}
	return []byte("[" + strings.Join(parts, ",") + "]")
}

func TestSpecDraftBriefListsDependencyDecision(t *testing.T) {
	h := specDraftBriefHarness(t, depWiringSlice(t, "S10", []string{"S1"}), true, func(P string) []clitest.Route {
		return depRoutes(P, "S10")
	})
	brief := runSpecDraftBrief(t, h)
	_, cited, _ := strings.Cut(brief, "\n## Cited decisions\n")
	cited, _, _ = strings.Cut(cited, "\n## ")
	if want := "- S10: adj 20 (key storage.one, decided 2026-12-05: Pick A) refs S1: Uncited one"; !strings.Contains(cited, want) {
		t.Fatalf("Cited decisions lacks %q:\n%s", want, cited)
	}
}

func TestSpecCheckBriefListsDependencyDecision(t *testing.T) {
	s10 := depSlice(t, "S10", nil, "Nothing cited.")
	s11 := depSlice(t, "S11", []string{"S1"}, "Nothing cited.")
	h := newHarness(t, func(o *harnessOpts) {
		o.project = func(p *registry.Project) { p.Adj = true }
		o.routesFor = func(P, W string) []clitest.Route {
			return append([]clitest.Route{
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "HEAD"}, Stdout: "abc\n"},
				{Tool: "git", Args: []string{"-C", P, "rev-parse", "--show-prefix"}},
				{Tool: "slicer", Args: []string{"show", "S10", "--json", "--lean", "--root", P}, Stdout: string(s10)},
				{Tool: "slicer", Args: []string{"show", "S11", "--json", "--lean", "--root", P}, Stdout: string(s11)},
				{Tool: "git", Args: []string{"-C", P, "status", "--porcelain"}, Prefix: true},
			}, depRoutes(P, "S11")...)
		}
	})
	h.deps.Adj = adjcli.Client{Bin: h.fake.Bin("adj")}
	h.runner.script = func(Request, int) (Result, error) {
		return Result{Exit: ExitOK, Session: "sess", Report: specReport}, nil
	}
	if _, err := RunSpecCheck(context.Background(), h.deps, specConfig(h, t)); err != nil {
		t.Fatal(err)
	}
	reqs := h.runner.requests()
	if len(reqs) != 1 {
		t.Fatalf("requests %d", len(reqs))
	}
	_, cited, _ := strings.Cut(reqs[0].Brief, "\n## Cited decisions\n")
	cited, _, _ = strings.Cut(cited, "\n## ")
	if n := strings.Count(cited, "- S11: adj 20 (key storage.one, decided 2026-12-05: Pick A) refs S1: Uncited one"); n != 1 {
		t.Fatalf("second slice line count %d:\n%s", n, cited)
	}
	if strings.Contains(cited, "- S10:") || strings.Contains(cited, "Check incomplete") {
		t.Fatalf("the slice without a dependency was read:\n%s", cited)
	}
}
