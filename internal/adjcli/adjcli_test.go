// SPDX-License-Identifier: GPL-3.0-or-later

package adjcli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clirun"
	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestMain(m *testing.M) {
	clitest.Main()
	os.Exit(clitest.Run(m))
}

const root = "/projects/ork"

func TestAdjInitArgv(t *testing.T) {
	args := []string{"init", "--root", root}
	fake := clitest.Install(t, clitest.Route{Tool: "adj", Args: args, Stdout: "initialized\n"})
	c := Client{Bin: fake.Bin("adj")}
	if err := c.Init(context.Background(), runrec.Writer{}, root); err != nil {
		t.Fatal(err)
	}
	if calls := fake.CallsTo("adj"); len(calls) != 1 || strings.Join(calls[0].Args, "\x00") != strings.Join(args, "\x00") {
		t.Fatalf("calls: %+v", calls)
	}
}

func recorded(name string) string {
	return filepath.Join("..", "..", "testdata", "cli", "adj", name)
}

func client(t *testing.T, routes ...clitest.Route) Client {
	t.Helper()
	return Client{Bin: clitest.Install(t, routes...).Bin("adj")}
}

func TestInboxNonEmpty(t *testing.T) {
	c := client(t, clitest.Route{Tool: "adj", Args: []string{"inbox", "--json", "--root", root}, File: recorded("inbox-nonempty.json")})
	recs, err := c.Inbox(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 2 {
		t.Fatalf("got %d records", len(recs))
	}
	r := recs[0]
	if r.ID != 11 || r.Status != "open" || r.Key != "ui.slicer-tui" || r.AskedBy != "claude" ||
		r.Created != "2026-10-18" || !strings.HasPrefix(r.Title, "Does ork reimplement") {
		t.Fatalf("first record: %+v", r)
	}
	if len(r.Options) < 2 || r.Options[0].Label != "cli-editor" || r.Options[0].Summary == "" {
		t.Fatalf("options: %+v", r.Options)
	}
	if r.Recommendation == nil || r.Recommendation.Label == "" || r.Recommendation.Reasoning == "" {
		t.Fatalf("recommendation: %+v", r.Recommendation)
	}
	if len(r.History) == 0 || r.History[0].Event != "ask" {
		t.Fatalf("history: %+v", r.History)
	}
	if recs[1].ID != 51 || recs[1].Key != "vendor.codex-ratelimit" {
		t.Fatalf("second record: %+v", recs[1])
	}
}

func TestInboxEmpty(t *testing.T) {
	c := client(t, clitest.Route{Tool: "adj", Args: []string{"inbox", "--json", "--root", root}, File: recorded("inbox-empty.json")})
	recs, err := c.Inbox(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 0 {
		t.Fatalf("got %d records", len(recs))
	}
}

func TestList(t *testing.T) {
	c := client(t, clitest.Route{Tool: "adj", Args: []string{"list", "--json", "--root", root}, File: recorded("list.json")})
	recs, err := c.List(context.Background(), root, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 55 {
		t.Fatalf("got %d records", len(recs))
	}
	first := recs[0]
	if first.ID != 1 || first.Status != "decided" || first.Key != "scope.v1" || first.DecidedBy != "jon" ||
		first.DecidedAt != "2026-10-18" || first.Decision == "" || first.Rationale == "" || first.Context == "" {
		t.Fatalf("first record: %+v", first)
	}
	for i := 1; i < len(recs); i++ {
		if recs[i].ID <= recs[i-1].ID {
			t.Fatalf("not in ID order at %d", i)
		}
	}
	var withRefs bool
	for _, r := range recs {
		if len(r.Refs) > 0 {
			withRefs = true
		}
	}
	if !withRefs {
		t.Fatal("no record kept its refs")
	}
}

func TestListStatusFilterIsPassed(t *testing.T) {
	c := client(t, clitest.Route{Tool: "adj", Args: []string{"list", "--json", "--status", "decided", "--root", root}, Stdout: `{"records": [{"id": 9, "status": "decided", "future": 1}], "more": true}`})
	recs, err := c.List(context.Background(), root, "decided")
	if err != nil || len(recs) != 1 || recs[0].ID != 9 {
		t.Fatalf("List: %+v, %v", recs, err)
	}
}

func TestErrorKeepsOutput(t *testing.T) {
	msg := "adj inbox: no repo root found: no .adjudicate.json in /x\n"
	c := client(t, clitest.Route{Tool: "adj", Args: []string{"inbox", "--json", "--root", root}, Stderr: msg, Exit: 1})
	_, err := c.Inbox(context.Background(), root)
	var ee *clirun.ExitError
	if !errors.As(err, &ee) || ee.Result.ExitCode != 1 || string(ee.Result.Stderr) != msg {
		t.Fatalf("error: %v", err)
	}
}

func TestCheckAskDecide(t *testing.T) {
	c := client(t,
		clitest.Route{Tool: "adj", Args: []string{"check", "storage.engine", "--json", "--root", root}, Stdout: `{"decided":[{"id":99,"key":"storage.engine-extra"}],"open":[{"id":7,"key":"storage.engine"}],"closed":[]}`},
		clitest.Route{Tool: "adj", Args: []string{"ask", "Which?", "--key", "storage.engine", "--ref", "S1", "--context", "Which?\nDecision key: storage.engine", "--by", "owner", "--root", root}, Stdout: "8\n"},
		clitest.Route{Tool: "adj", Args: []string{"decide", "8", "--text", "yes", "--why", "why", "--by", "owner", "--root", root}, Stdout: "8\n"})
	w := runrec.Writer{}
	state, id, err := c.Check(context.Background(), w, root, "storage.engine")
	if err != nil || state != "open" || id != 7 {
		t.Fatalf("check: %s %d %v", state, id, err)
	}
	id, err = c.Ask(context.Background(), w, root, "Which?", "storage.engine", "S1", "Which?\nDecision key: storage.engine", "owner")
	if err != nil || id != 8 {
		t.Fatalf("ask: %d %v", id, err)
	}
	if err := c.Decide(context.Background(), w, root, id, "yes", "why", "owner"); err != nil {
		t.Fatal(err)
	}
}

func TestAdjAnswerCallErrors(t *testing.T) {
	for _, verb := range []string{"check", "ask", "decide"} {
		t.Run(verb, func(t *testing.T) {
			c := client(t, clitest.Route{Tool: "adj", Args: []string{verb}, Prefix: true, Stderr: `{"error":{"code":"io","message":"verbatim failure"}}`, Exit: 3})
			w := runrec.Writer{}
			var err error
			switch verb {
			case "check":
				_, _, err = c.Check(context.Background(), w, root, "area.topic")
			case "ask":
				_, err = c.Ask(context.Background(), w, root, "Title", "area.topic", "S1", "context", "owner")
			case "decide":
				err = c.Decide(context.Background(), w, root, 3, "yes", "why", "owner")
			}
			var te *clirun.ToolError
			if !errors.As(err, &te) || te.Code != "io" || te.Message != "verbatim failure" {
				t.Fatalf("error: %v", err)
			}
		})
	}
}

func TestCheckExactKeyStates(t *testing.T) {
	for _, tc := range []struct {
		json, state string
		id          int
	}{
		{`{"decided":[{"id":1,"key":"area.topic"}],"open":[{"id":2,"key":"area.topic"}]}`, "decided", 1},
		{`{"closed":[{"id":3,"key":"area.topic"}]}`, "closed", 3},
		{`{"decided":[{"id":4,"key":"area.topic-more"}]}`, "not found", 0},
	} {
		t.Run(tc.state, func(t *testing.T) {
			c := client(t, clitest.Route{Tool: "adj", Args: []string{"check"}, Prefix: true, Stdout: tc.json})
			state, id, err := c.Check(context.Background(), runrec.Writer{}, root, "area.topic")
			if err != nil || state != tc.state || id != tc.id {
				t.Fatalf("check: %s %d %v", state, id, err)
			}
		})
	}
}

func TestAskRejectsBadID(t *testing.T) {
	for _, out := range []string{"", "0", "-1", "created 2"} {
		t.Run(out, func(t *testing.T) {
			c := client(t, clitest.Route{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stdout: out})
			if _, err := c.Ask(context.Background(), runrec.Writer{}, root, "Title", "area.topic", "S1", "context", "owner"); err == nil {
				t.Fatalf("accepted %q", out)
			}
		})
	}
}

func TestAdjPlainAnswerErrorsHideArgv(t *testing.T) {
	for _, verb := range []string{"ask", "decide"} {
		t.Run(verb, func(t *testing.T) {
			stderr := "adj " + verb + ": record 5 is not open"
			c := client(t, clitest.Route{Tool: "adj", Args: []string{verb}, Prefix: true, Stderr: stderr + "\n", Exit: 1})
			var err error
			if verb == "ask" {
				_, err = c.Ask(context.Background(), runrec.Writer{}, root, "Title", "a.b", "S1", "private context", "owner")
			} else {
				err = c.Decide(context.Background(), runrec.Writer{}, root, 5, "private answer", "private reason", "owner")
			}
			want := "adj: exit 1: " + stderr
			if err == nil || err.Error() != want {
				t.Fatalf("error = %v; want %s", err, want)
			}
		})
	}
}

func TestAdjClientShowAskAndDecideOption(t *testing.T) {
	c := client(t,
		clitest.Route{Tool: "adj", Args: []string{"show", "12", "--json", "--root", root}, Stdout: `{"id":12,"title":"Which?","status":"open"}`},
		clitest.Route{Tool: "adj", Args: []string{"ask", "Which?", "--key", "a.b", "--context", "C", "--option", "a:A", "--option", "b:B", "--tradeoffs", "a:T", "--recommend", "a", "--reasoning", "R", "--ref", "X", "--tag", "tag", "--by", "NAME", "--root", root}, Stdout: "12\n"},
		clitest.Route{Tool: "adj", Args: []string{"decide", "12", "a", "--why", "W", "--by", "NAME", "--root", root}},
	)
	r, err := c.Show(context.Background(), root, 12)
	if err != nil || r.ID != 12 || r.Title != "Which?" {
		t.Fatalf("show: %+v %v", r, err)
	}
	id, err := c.AskQuestion(context.Background(), runrec.Writer{}, root, AskSpec{Title: "Which?", Key: "a.b", Context: "C", Options: []AskOption{{Label: "a", Summary: "A", Tradeoffs: "T"}, {Label: "b", Summary: "B"}}, Recommend: "a", Reasoning: "R", Refs: []string{"X"}, Tags: []string{"tag"}, By: "NAME"})
	if err != nil || id != 12 {
		t.Fatalf("ask: %d %v", id, err)
	}
	if err := c.DecideOption(context.Background(), runrec.Writer{}, root, 12, "a", "W", "NAME"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("adjcli.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, verb := range []string{`"reject"`, `"supersede"`, `"withdraw"`} {
		if strings.Contains(string(b), verb) {
			t.Fatal("forbidden verb", verb)
		}
	}
}

func TestAdjRecordErrorsHideArgv(t *testing.T) {
	for _, verb := range []string{"show", "check", "ask", "decide"} {
		t.Run(verb, func(t *testing.T) {
			c := client(t, clitest.Route{Tool: "adj", Args: []string{verb}, Prefix: true, Stderr: "disk full\n", Exit: 1})
			var err error
			switch verb {
			case "show":
				_, err = c.Show(context.Background(), root, 12)
			case "check":
				_, _, err = c.Check(context.Background(), runrec.Writer{}, root, "private.key")
			case "ask":
				_, err = c.AskQuestion(context.Background(), runrec.Writer{}, root, AskSpec{Title: "private title", Context: "private context"})
			case "decide":
				err = c.DecideOption(context.Background(), runrec.Writer{}, root, 12, "private label", "private reason", "owner")
			}
			if err == nil || err.Error() != "adj: exit 1: disk full" {
				t.Fatalf("error %v", err)
			}
		})
	}
	for _, out := range []string{"", "0", "-1", "created 12"} {
		c := client(t, clitest.Route{Tool: "adj", Args: []string{"ask"}, Prefix: true, Stdout: out})
		if _, err := c.AskQuestion(context.Background(), runrec.Writer{}, root, AskSpec{Title: "Title"}); err == nil {
			t.Fatalf("accepted id %q", out)
		}
	}
}

func TestContractReadsVersionAndPin(t *testing.T) {
	for _, tc := range []struct {
		stdout string
		pinned *int
	}{
		{`{"contract":"adj-json v1","version":1,"pinned":null}`, nil},
		{`{"contract":"adj-json v1","version":1,"pinned":1,"extra":true}`, &[]int{1}[0]},
	} {
		c := client(t, clitest.Route{Tool: "adj", Args: []string{"contract", "--json", "--root", root}, Stdout: tc.stdout})
		got, err := c.Contract(context.Background(), root)
		if err != nil {
			t.Fatal(err)
		}
		if got.Version != 1 || got.Contract != "adj-json v1" {
			t.Fatalf("contract: %+v", got)
		}
		if (got.Pinned == nil) != (tc.pinned == nil) || (got.Pinned != nil && *got.Pinned != *tc.pinned) {
			t.Fatalf("pinned: %+v, want %v", got.Pinned, tc.pinned)
		}
	}
}

func TestSetPinAndUnsetPinRunTheAdjCommands(t *testing.T) {
	fake := clitest.Install(t,
		clitest.Route{Tool: "adj", Args: []string{"contract", "pin", "1", "--root", root}, Stdout: "pinned\n"},
		clitest.Route{Tool: "adj", Args: []string{"contract", "unpin", "--root", root}, Stdout: "unpinned\n"},
	)
	c := Client{Bin: fake.Bin("adj")}
	if err := c.SetPin(context.Background(), root, 1); err != nil {
		t.Fatal(err)
	}
	if err := c.UnsetPin(context.Background(), root); err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"contract", "pin", "1", "--root", root},
		{"contract", "unpin", "--root", root},
	}
	var got [][]string
	for _, call := range fake.CallsTo("adj") {
		got = append(got, call.Args)
	}
	if len(got) != len(want) {
		t.Fatalf("calls %v, want %v", got, want)
	}
	for i := range want {
		if strings.Join(got[i], " ") != strings.Join(want[i], " ") {
			t.Fatalf("calls %v, want %v", got, want)
		}
	}
}

func TestContractMismatchComesBackAsAToolError(t *testing.T) {
	c := client(t, clitest.Route{
		Tool: "adj", Args: []string{"inbox", "--json", "--root", root}, Exit: 1,
		Stdout: `{"error":{"code":"contract_mismatch","message":"pins adj-json v2, speaks adj-json v1"}}`,
	})
	_, err := c.Inbox(context.Background(), root)
	var te *clirun.ToolError
	if !errors.As(err, &te) || te.Code != "contract_mismatch" {
		t.Fatalf("error: %v", err)
	}
}
