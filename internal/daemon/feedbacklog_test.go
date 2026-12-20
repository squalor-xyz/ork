// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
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

// fbLogKey is the filing key of the log entry above.
func fbLogKey() string {
	return engine.ToolFeedbackKey("slicer", "friction", fbLogProposal)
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

// stagedKeys are the keys of the feedback inbox's staged entries.
func (r *feedbackRig) stagedKeys(t *testing.T) []string {
	t.Helper()
	list, err := r.d.runs.deps.Inbox.List()
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, e := range list {
		keys = append(keys, e.Key)
	}
	return keys
}

// A slicer log entry is staged on the decided fetch, once, with the item it names,
// and adj is asked nothing (S726, *proposed*; S2098).
func TestSlicerFeedbackLogEntryIsStagedOnTheDecidedFetch(t *testing.T) {
	r := newFeedbackLogRig(t, []clitest.Reply{{Stdout: fbLogBody}}, []clitest.Reply{{Stdout: adjRecords(t)}})
	r.refreshSlicerDecided(t)
	r.refreshSlicerDecided(t)
	if feedback := verbCalls(r.f, "slicer", "feedback"); len(feedback) != 2 {
		t.Fatalf("slicer feedback ran %d times, want once per fetch", len(feedback))
	}
	if n := len(verbCalls(r.f, "adj", "ask")) + len(verbCalls(r.f, "adj", "decide")); n != 0 {
		t.Errorf("ork asked or decided in adj %d times, want none", n)
	}
	if got := r.stagedKeys(t); len(got) != 1 || got[0] != fbLogKey() {
		t.Fatalf("staged keys %q, want [%s]", got, fbLogKey())
	}
	list, _ := r.d.runs.deps.Inbox.List()
	if src := list[0].Sources; len(src) != 1 || src[0].Item != "S10" {
		t.Errorf("sources %+v, want one from item S10", src)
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

// An entry whose key adj already holds is not staged, and a later fetch that
// reads the same log stages nothing new.
func TestSlicerFeedbackLogHeldEntryIsNotStaged(t *testing.T) {
	held := engine.ToolFeedbackAskKey(fbLogKey())
	r := newFeedbackLogRig(t, []clitest.Reply{{Stdout: fbLogBody}}, []clitest.Reply{
		{Stdout: adjRecords(t, adjcli.Record{ID: 12, Key: held, Status: "closed"})},
	})
	r.refreshSlicerDecided(t)
	r.refreshSlicerDecided(t)
	if got := r.stagedKeys(t); len(got) != 0 {
		t.Errorf("staged keys %q, want none for a key adj holds", got)
	}
	if n := len(verbCalls(r.f, "adj", "ask")); n != 0 {
		t.Errorf("adj ask ran %d times, want none", n)
	}
}

// A read that fails stages nothing and asks nothing, and the next fetch reads the
// log again and stages the entry.
func TestSlicerFeedbackLogReadFailureStagesNothingAndRetries(t *testing.T) {
	r := newFeedbackLogRig(t, []clitest.Reply{
		{Exit: 3, Stderr: "slicer: broken"},
		{Stdout: fbLogBody},
	}, []clitest.Reply{{Stdout: adjRecords(t)}})
	r.refreshSlicerDecided(t)
	if n := len(verbCalls(r.f, "slicer", "feedback")); n != 1 {
		t.Fatalf("slicer feedback ran %d times, want 1", n)
	}
	if got := r.stagedKeys(t); len(got) != 0 {
		t.Fatalf("a failed read staged %q", got)
	}
	// The failure did not stop the decided fetch: refreshSlicerDecided returned
	// and the part is the source's, so the next fetch reads the log again.
	r.refreshSlicerDecided(t)
	if n := len(verbCalls(r.f, "slicer", "feedback")); n != 2 {
		t.Errorf("the next fetch ran slicer feedback %d times in all, want 2", n)
	}
	if got := r.stagedKeys(t); len(got) != 1 || got[0] != fbLogKey() {
		t.Errorf("staged keys after the retry %q, want [%s]", got, fbLogKey())
	}
}
