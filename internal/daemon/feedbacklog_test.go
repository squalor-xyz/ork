// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/adjcli"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/engine"
)

const (
	fbLogEntry    = `{"at":"2026-11-30T01:00:00Z","kind":"friction","text":"Print the run id\nhad to run ork status","item":"S10"}`
	fbLogBody     = `{"path":".slicer/feedback.md","entries":[` + fbLogEntry + `]}`
	fbLogProposal = "Print the run id"
)

// fbLogAskKey is the adj key of the question about the log entry above.
func fbLogAskKey() string {
	return engine.ToolFeedbackAskKey(engine.ToolFeedbackKey("slicer", "friction", fbLogProposal))
}

func adjRecords(t *testing.T, records ...adjcli.Record) string {
	t.Helper()
	raw, err := json.Marshal(struct {
		Records []adjcli.Record `json:"records"`
	}{records})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// newFeedbackLogRig is a feedbackRig whose slicer project has adj and whose
// slicer feedback log answers feedback, in order (the last answer repeats);
// adj list answers lists the same way.
func newFeedbackLogRig(t *testing.T, feedback []clitest.Reply, lists []clitest.Reply) *feedbackRig {
	t.Helper()
	r := newFeedbackRig(t,
		clitest.Route{Tool: "slicer", Args: []string{"feedback"}, Prefix: true, Seq: feedback},
		clitest.Route{Tool: "adj", Args: []string{"list"}, Prefix: true, Seq: lists},
	)
	r.sl.Adj = true
	return r
}

// verbCalls are the calls of tool whose first argument is verb.
func verbCalls(f *clitest.Fake, tool, verb string) [][]string {
	var out [][]string
	for _, c := range f.CallsTo(tool) {
		if len(c.Args) > 0 && c.Args[0] == verb {
			out = append(out, c.Args)
		}
	}
	return out
}

func (r *feedbackRig) refreshSlicerDecided(t *testing.T) {
	t.Helper()
	r.src.put("slicer", decidedPart())
	refreshDecided(t, r.d, r.sl)
}

func TestSlicerFeedbackLogEntryIsAskedOnTheDecidedFetch(t *testing.T) {
	r := newFeedbackLogRig(t, []clitest.Reply{{Stdout: fbLogBody}}, []clitest.Reply{{Stdout: adjRecords(t)}})
	r.refreshSlicerDecided(t)
	feedback := verbCalls(r.f, "slicer", "feedback")
	if want := []string{"feedback", "--json", "--lean", "--root", r.sl.Path}; len(feedback) != 1 || !reflect.DeepEqual(feedback[0], want) {
		t.Fatalf("slicer feedback calls %q, want one %q", feedback, want)
	}
	asks := verbCalls(r.f, "adj", "ask")
	if len(asks) != 1 {
		t.Fatalf("adj ask calls %q, want one", asks)
	}
	ask := asks[0]
	if ask[1] != "Tool feedback (friction, slicer): "+fbLogProposal {
		t.Errorf("title %q", ask[1])
	}
	if got := flagValuesOf(ask, "--key"); !reflect.DeepEqual(got, []string{fbLogAskKey()}) {
		t.Errorf("key %q, want %s", got, fbLogAskKey())
	}
	if got := flagValuesOf(ask, "--root"); !reflect.DeepEqual(got, []string{r.sl.Path}) {
		t.Errorf("root %q, want the slicer project %s", got, r.sl.Path)
	}
	if n := len(verbCalls(r.f, "adj", "decide")); n != 0 {
		t.Errorf("ork decided a record: %d adj decide calls", n)
	}
}

func TestSlicerFeedbackLogOtherProjectsAreNotRead(t *testing.T) {
	r := newFeedbackLogRig(t, []clitest.Reply{{Stdout: fbLogBody}}, []clitest.Reply{{Stdout: adjRecords(t)}})
	// A project that adj serves but slicer does not name.
	r.src.put(r.p.Name, decidedPart())
	refreshDecided(t, r.d, r.p)
	// The slicer project without adj: the cache would not read it, so the pass
	// is called directly.
	noAdj := r.sl
	noAdj.Adj = false
	r.d.askSlicerFeedbackLog(context.Background(), noAdj)
	if calls := r.f.CallsTo("adj"); len(calls) != 0 {
		t.Errorf("adj was called: %q", calls)
	}
	if calls := verbCalls(r.f, "slicer", "feedback"); len(calls) != 0 {
		t.Errorf("slicer feedback was called: %q", calls)
	}
}

func TestSlicerFeedbackLogAnsweredEntryIsNotAskedAgain(t *testing.T) {
	key := fbLogAskKey()
	r := newFeedbackLogRig(t, []clitest.Reply{{Stdout: fbLogBody}}, []clitest.Reply{
		{Stdout: adjRecords(t)},
		{Stdout: adjRecords(t, adjcli.Record{ID: 12, Key: key, Status: "open"})},
		{Stdout: adjRecords(t, adjcli.Record{ID: 12, Key: key, Status: "decided", Decision: "drop"})},
	})
	r.refreshSlicerDecided(t)
	if n := len(verbCalls(r.f, "adj", "ask")); n != 1 {
		t.Fatalf("the first fetch made %d asks, want 1", n)
	}
	r.refreshSlicerDecided(t) // the record is open
	r.refreshSlicerDecided(t) // the record is decided drop
	r.refreshSlicerDecided(t)
	if n := len(verbCalls(r.f, "adj", "ask")); n != 1 {
		t.Errorf("later fetches asked again: %d asks, want 1", n)
	}
	if n := len(verbCalls(r.f, "adj", "list")); n != 4 {
		t.Errorf("adj list ran %d times, want once per fetch", n)
	}
	if adds, _ := filingCalls(r.f); len(adds) != 0 {
		t.Errorf("a drop filed a slice: %q", adds)
	}
}

// The ask's own context, with its record decided file, is what the existing
// filing path reads back (S388).
func TestSlicerFeedbackLogFileAnswerFilesASlice(t *testing.T) {
	r := newFeedbackLogRig(t, []clitest.Reply{{Stdout: fbLogBody}}, []clitest.Reply{{Stdout: adjRecords(t)}})
	r.refreshSlicerDecided(t)
	asks := verbCalls(r.f, "adj", "ask")
	if len(asks) != 1 {
		t.Fatalf("adj ask calls %q, want one", asks)
	}
	contexts := flagValuesOf(asks[0], "--context")
	if len(contexts) != 1 {
		t.Fatalf("context %q", contexts)
	}
	rec := adjcli.Record{ID: 12, Key: fbLogAskKey(), Status: "decided", Decision: "file", Context: contexts[0], DecidedBy: "jon"}
	r.src.put("slicer", decidedPart(rec))
	refreshDecided(t, r.d, r.sl)
	refreshDecided(t, r.d, r.sl)
	adds, promotes := filingCalls(r.f)
	key := engine.ToolFeedbackKey("slicer", "friction", fbLogProposal)
	want := []string{"add", fbLogProposal, "--key", key, "--render", "--json", "--lean", "--root", r.sl.Path}
	if len(adds) != 1 || !reflect.DeepEqual(adds[0], want) {
		t.Fatalf("slicer add calls %q, want one %q", adds, want)
	}
	if !strings.HasPrefix(key, "tool-feedback-slicer-") || len(promotes) != 1 {
		t.Errorf("key %q, promotes %q", key, promotes)
	}
}

func TestSlicerFeedbackLogReadFailureAsksNothingAndRetries(t *testing.T) {
	r := newFeedbackLogRig(t, []clitest.Reply{
		{Exit: 3, Stderr: "slicer: broken"},
		{Stdout: fbLogBody},
	}, []clitest.Reply{{Stdout: adjRecords(t)}})
	r.refreshSlicerDecided(t)
	if n := len(verbCalls(r.f, "slicer", "feedback")); n != 1 {
		t.Fatalf("slicer feedback ran %d times, want 1", n)
	}
	if calls := r.f.CallsTo("adj"); len(calls) != 0 {
		t.Fatalf("a failed read still ran adj: %q", calls)
	}
	// The failure did not stop the decided fetch: refreshSlicerDecided returned
	// and the part is the source's, so the next fetch reads the log again.
	r.refreshSlicerDecided(t)
	if n := len(verbCalls(r.f, "slicer", "feedback")); n != 2 {
		t.Errorf("the next fetch ran slicer feedback %d times in all, want 2", n)
	}
	if n := len(verbCalls(r.f, "adj", "ask")); n != 1 {
		t.Errorf("the retry made %d asks, want 1", n)
	}
}
