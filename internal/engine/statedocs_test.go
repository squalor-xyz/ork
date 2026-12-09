// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestRunrecJSONFields(t *testing.T) {
	for name, tc := range map[string]struct {
		src    string
		want   map[string]string
		wantOK bool
	}{
		"tagged fields": {
			"package runrec\n\ntype CheckRecord struct {\n\tRound int `json:\"round\"`\n\tBaseRed []string `json:\"base_red,omitempty\"`\n}\n",
			map[string]string{"round": "CheckRecord", "base_red": "CheckRecord"}, true,
		},
		"dash and untagged left out": {
			"package runrec\n\ntype CheckRecord struct {\n\tRound int `json:\"round\"`\n\tSkip int `json:\"-\"`\n\tPlain int\n\tOther int `yaml:\"other\"`\n}\n",
			map[string]string{"round": "CheckRecord"}, true,
		},
		"two types": {
			"package runrec\n\ntype CheckRecord struct {\n\tRound int `json:\"round\"`\n}\n\ntype Record struct {\n\tState string `json:\"state\"`\n}\n",
			map[string]string{"round": "CheckRecord", "state": "Record"}, true,
		},
		"does not parse": {"package runrec\n\ntype CheckRecord struct {\n", nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			got, ok := runrecJSONFields([]byte(tc.src))
			if ok != tc.wantOK || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("runrecJSONFields = %v, %v; want %v, %v", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}

func TestUndocumentedRunrecFields(t *testing.T) {
	base := map[string]string{"round": "CheckRecord"}
	work := map[string]string{"round": "CheckRecord", "base_red": "CheckRecord", "base_log": "CheckRecord"}
	got := undocumentedRunrecFields(work, base, "| `round` | the round |\n| `base_log` | the log |\n")
	if want := []string{"base_red (CheckRecord)"}; !reflect.DeepEqual(got, want) {
		t.Errorf("undocumentedRunrecFields = %q, want %q", got, want)
	}
	got = undocumentedRunrecFields(work, base, "`base_red_problems` and `base_log`\n")
	if want := []string{"base_red (CheckRecord)"}; !reflect.DeepEqual(got, want) {
		t.Errorf("partial word: undocumentedRunrecFields = %q, want %q", got, want)
	}
	got = undocumentedRunrecFields(work, base, "nothing here")
	if want := []string{"base_log (CheckRecord)", "base_red (CheckRecord)"}; !reflect.DeepEqual(got, want) {
		t.Errorf("sorted: undocumentedRunrecFields = %q, want %q", got, want)
	}
	if got := undocumentedRunrecFields(work, base, "base_red, base_log"); got != nil {
		t.Errorf("all named: undocumentedRunrecFields = %q, want nil", got)
	}
}

const (
	stateDocsBase = "package runrec\n\ntype CheckRecord struct {\n\tRound int `json:\"round\"`\n}\n"
	stateDocsWork = "package runrec\n\ntype CheckRecord struct {\n\tRound int `json:\"round\"`\n\tBaseRed []string `json:\"base_red,omitempty\"`\n}\n"
)

// stateDocsBody returns the body of the brief's Run record fields missing from
// docs/state.md section.
func stateDocsBody(brief string) (string, bool) {
	_, body, found := strings.Cut(brief, "## Run record fields missing from docs/state.md\n\n")
	if !found {
		return "", false
	}
	body, _, _ = strings.Cut(body, "\n## ")
	return body, true
}

func TestStateDocsSectionNamesTheNewField(t *testing.T) {
	h := globGrantHarness(t, map[string]string{runrecSourcePath: stateDocsWork, stateDocPath: "# State\n\nNo field is named here.\n"},
		runrecSourcePath+"\x00", func(W string) clitest.Route { return baseOverlayShow(W, runrecSourcePath, stateDocsBase) })
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if rec.Pending != nil {
		t.Errorf("the run paused: %+v", rec.Pending)
	}
	body, found := stateDocsBody(baseOverlayReviewer(t, h).Brief)
	if !found {
		t.Fatal("reviewer brief lacks the Run record fields missing from docs/state.md section")
	}
	for _, want := range []string{"- `base_red` (CheckRecord)", "advisory"} {
		if !strings.Contains(body, want) {
			t.Errorf("section lacks %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "`round`") {
		t.Errorf("section names round, which the base has:\n%s", body)
	}
}

func TestStateDocsSectionAbsent(t *testing.T) {
	show := func(W string) clitest.Route { return baseOverlayShow(W, runrecSourcePath, stateDocsBase) }
	for name, tc := range map[string]struct {
		changed string
		doc     string
		base    []func(W string) clitest.Route
	}{
		"record.go not changed":   {"internal/x/other.go\x00", "# State\n", []func(W string) clitest.Route{show}},
		"field named in state.md": {runrecSourcePath + "\x00", "# State\n\n`base_red` lists tests.\n", []func(W string) clitest.Route{show}},
		"base copy unreadable":    {runrecSourcePath + "\x00", "# State\n", nil},
	} {
		t.Run(name, func(t *testing.T) {
			h := globGrantHarness(t, map[string]string{runrecSourcePath: stateDocsWork, stateDocPath: tc.doc}, tc.changed, tc.base...)
			rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
			if rec.Pending != nil {
				t.Errorf("the run paused: %+v", rec.Pending)
			}
			if body, found := stateDocsBody(baseOverlayReviewer(t, h).Brief); found {
				t.Errorf("brief has a Run record fields missing from docs/state.md section:\n%s", body)
			}
		})
	}
}
