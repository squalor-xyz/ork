// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/daemon"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
)

// resyncApp answers matrix.resync: a preview for a dry run, the write otherwise.
func resyncApp(t *testing.T, calls *[]daemon.MatrixResyncParams, preview, written daemon.MatrixResyncResult, input string) *App {
	t.Helper()
	return &App{Input: strings.NewReader(input), Call: func(_ context.Context, method string, params, result any) error {
		p, ok := params.(daemon.MatrixResyncParams)
		if method != daemon.MethodMatrixResync || !ok {
			t.Errorf("unexpected call %s %+v", method, params)
			return &ipc.Error{Code: daemon.CodeNotFound, Message: "unexpected call"}
		}
		*calls = append(*calls, p)
		reply := preview
		if !p.DryRun {
			reply = written
		}
		b, err := json.Marshal(reply)
		if err != nil {
			return err
		}
		return json.Unmarshal(b, result)
	}}
}

// TestRolesMatrixResyncAsksAndEnterIsNo: a change is previewed with its steps and
// uncommitted files, then asked about. Only a yes writes, bound to the preview's
// digest. Enter is no. --yes writes without asking. When the matrix already
// matches and only its files are uncommitted, the question is to commit them.
func TestRolesMatrixResyncAsksAndEnterIsNo(t *testing.T) {
	change := daemon.MatrixResyncResult{Project: "p", Status: daemon.CopyWouldChange, Steps: copyStepsRemove, Digest: "sha256:d1", Uncommitted: []string{".slicer/relay-roles.json"}}
	onlyFiles := daemon.MatrixResyncResult{Project: "p", Status: daemon.CopyUnchanged, Digest: "sha256:d2", Uncommitted: []string{".slicer/relay-roles.json"}}
	written := daemon.MatrixResyncResult{Project: "p", Status: daemon.CopyChanged, Steps: copyStepsRemove}
	const overwrite = "Overwrite p's role matrix with ork's? Its own spec check and UI pass rows stay. [y/N] "
	const commit = "Commit p's matrix files? [y/N] "
	for _, tc := range []struct {
		name    string
		preview daemon.MatrixResyncResult
		args    []string
		input   string
		ask     string // the question printed, or "" for none
		digest  string // the digest the write sends, or "" for no write
	}{
		{"enter", change, []string{"p"}, "\n", overwrite, ""},
		{"closed input", change, []string{"p"}, "", overwrite, ""},
		{"n", change, []string{"p"}, "n\n", overwrite, ""},
		{"y", change, []string{"p"}, "y\n", overwrite, "sha256:d1"},
		{"yes flag", change, []string{"--yes", "p"}, "", "", "sha256:d1"},
		{"only files, enter", onlyFiles, []string{"p"}, "\n", commit, ""},
		{"only files, y", onlyFiles, []string{"p"}, "y\n", commit, "sha256:d2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []daemon.MatrixResyncParams
			code, stdout, stderr := run(t, resyncApp(t, &calls, tc.preview, written, tc.input), append([]string{"roles", "matrix", "resync"}, tc.args...)...)
			if code != ExitOK {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			if !strings.Contains(stdout, "commit first: .slicer/relay-roles.json") {
				t.Errorf("uncommitted file not printed:\n%s", stdout)
			}
			asked := strings.Contains(stdout, "[y/N] ")
			if asked != (tc.ask != "") || tc.ask != "" && !strings.Contains(stdout, tc.ask) {
				t.Errorf("question %q not printed as expected:\n%s", tc.ask, stdout)
			}
			want := []daemon.MatrixResyncParams{{Project: "p", DryRun: true}}
			if tc.digest != "" {
				want = append(want, daemon.MatrixResyncParams{Project: "p", Expect: tc.digest})
			}
			// A written change names its step count and does not repeat the steps the
			// preview showed.
			if tc.digest != "" && tc.preview.Status == daemon.CopyWouldChange && (!strings.Contains(stdout, "p: changed (3 steps)") || strings.Count(stdout, "remove r9") != 1) {
				t.Errorf("written output repeats the preview or lacks the step count:\n%s", stdout)
			}
			if !reflect.DeepEqual(calls, want) {
				t.Fatalf("calls\n got %+v\nwant %+v", calls, want)
			}
		})
	}
}

// TestRolesMatrixResyncWithNothingToChangeWritesWithoutAsking: a matrix that
// matches ork's and has no uncommitted edits asks nothing. Its write is bound to
// the digest the preview gave, and it stores the mark and clears drift.
func TestRolesMatrixResyncWithNothingToChangeWritesWithoutAsking(t *testing.T) {
	var calls []daemon.MatrixResyncParams
	unchanged := daemon.MatrixResyncResult{Project: "p", Status: daemon.CopyUnchanged, Digest: "sha256:d0"}
	code, stdout, stderr := run(t, resyncApp(t, &calls, unchanged, unchanged, ""), "roles", "matrix", "resync", "p")
	if code != ExitOK || strings.Contains(stdout, "[y/N]") || !strings.Contains(stdout, "p: role matrix matches ork's; drift cleared") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	want := []daemon.MatrixResyncParams{{Project: "p", DryRun: true}, {Project: "p", Expect: "sha256:d0"}}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls %+v, want %+v", calls, want)
	}
}

// TestRolesMatrixPinUnpinUsage: pin, unpin and resync each take exactly one
// PROJECT, call their daemon method, and refuse any other count without a call.
func TestRolesMatrixPinUnpinUsage(t *testing.T) {
	for _, tc := range []struct {
		verb string
		want []any
	}{
		{"pin", []any{daemon.MatrixSetPinParams{Project: "p", Pinned: true}}},
		{"unpin", []any{daemon.MatrixSetPinParams{Project: "p", Pinned: false}}},
		// An unchanged matrix is previewed, then written without asking.
		{"resync", []any{daemon.MatrixResyncParams{Project: "p", DryRun: true}, daemon.MatrixResyncParams{Project: "p"}}},
	} {
		var calls []any
		app := &App{Call: func(_ context.Context, method string, params, result any) error {
			calls = append(calls, params)
			var reply any
			switch method {
			case daemon.MethodMatrixSetPin:
				p := params.(daemon.MatrixSetPinParams)
				reply = daemon.MatrixSetPinResult{Project: p.Project, Pinned: p.Pinned}
			case daemon.MethodMatrixResync:
				reply = daemon.MatrixResyncResult{Project: "p", Status: daemon.CopyUnchanged}
			default:
				t.Errorf("unexpected method %s", method)
				return &ipc.Error{Code: daemon.CodeNotFound, Message: "unexpected call"}
			}
			b, err := json.Marshal(reply)
			if err != nil {
				return err
			}
			return json.Unmarshal(b, result)
		}}
		code, _, stderr := run(t, app, "roles", "matrix", tc.verb, "p")
		if code != ExitOK || !reflect.DeepEqual(calls, tc.want) {
			t.Fatalf("%s p: exit %d, calls %+v, want %+v: %s", tc.verb, code, calls, tc.want, stderr)
		}
		for _, args := range [][]string{{}, {"p", "q"}} {
			calls = nil
			if code, _, _ := run(t, app, append([]string{"roles", "matrix", tc.verb}, args...)...); code != ExitUsage || len(calls) != 0 {
				t.Errorf("%s %v: exit %d, %d calls, want a usage error and no call", tc.verb, args, code, len(calls))
			}
		}
	}
}

// projectLine is the line of projects list or projects show whose first word is
// name, or "" when there is none.
func projectLine(text, name string) string {
	for _, l := range strings.Split(text, "\n") {
		if f := strings.Fields(l); len(f) > 0 && f[0] == name {
			return l
		}
	}
	return ""
}

// TestStatusAndProjectsShowTheMatrixPin: an unpinned or drifted project is marked
// in ork status and ork projects list, a drifted one also names the resync and
// unpin commands, a pinned one is unmarked, and projects show has the matrix_pin
// row, source for ork.
func TestStatusAndProjectsShowTheMatrixPin(t *testing.T) {
	for _, tc := range []struct {
		name, pin string
		marked    string
		guide     bool
	}{
		{"pinned", "", "", false},
		{"unpinned", daemon.MatrixPinUnpinned, "p (matrix unpinned): needs you", false},
		{"drifted", daemon.MatrixPinDrifted, "p (matrix drifted): needs you", true},
	} {
		t.Run("status "+tc.name, func(t *testing.T) {
			app := &App{Call: func(_ context.Context, method string, _, result any) error {
				if method != daemon.MethodStatus {
					return &ipc.Error{Code: daemon.CodeNotFound, Message: "unexpected call " + method}
				}
				b, err := json.Marshal(daemon.StatusResult{Projects: []daemon.ProjectStatus{{Name: "p", Path: "/x", MatrixPin: tc.pin}}})
				if err != nil {
					return err
				}
				return json.Unmarshal(b, result)
			}}
			code, stdout, stderr := run(t, app, "status")
			if code != ExitOK {
				t.Fatalf("status exit %d: %s", code, stderr)
			}
			if tc.marked == "" {
				if strings.Contains(stdout, "(matrix") {
					t.Errorf("pinned project marked:\n%s", stdout)
				}
			} else if !strings.Contains(stdout, tc.marked) {
				t.Errorf("status has no %q:\n%s", tc.marked, stdout)
			}
			guided := strings.Contains(stdout, "take ork's: ork roles matrix resync p") && strings.Contains(stdout, "keep this one: ork roles matrix unpin p")
			if guided != tc.guide {
				t.Errorf("resync and unpin guidance printed %v, want %v:\n%s", guided, tc.guide, stdout)
			}
		})
	}

	list := []registry.Project{
		{Name: "p", Path: "/x"},
		{Name: "q", Path: "/y", MatrixUnpinned: true},
		{Name: "r", Path: "/z", MatrixDrifted: true},
	}
	var out bytes.Buffer
	printProjects(&out, list)
	for _, tc := range []struct{ name, want string }{{"p", ""}, {"q", "matrix=unpinned"}, {"r", "matrix=drifted"}} {
		line := projectLine(out.String(), tc.name)
		switch {
		case line == "":
			t.Errorf("projects list has no line for %s:\n%s", tc.name, out.String())
		case tc.want == "" && strings.Contains(line, "matrix="):
			t.Errorf("projects list marks pinned %s: %q", tc.name, line)
		case tc.want != "" && !strings.Contains(line, tc.want):
			t.Errorf("projects list line %q has no %s", line, tc.want)
		}
	}

	for _, tc := range []struct {
		name string
		proj registry.Project
		want string
	}{
		{"p", registry.Project{Name: "p"}, "pinned"},
		{"q", registry.Project{Name: "q", MatrixUnpinned: true}, "unpinned"},
		{"r", registry.Project{Name: "r", MatrixDrifted: true}, "drifted"},
		{"ork", registry.Project{Name: "ork"}, "source"},
	} {
		var show bytes.Buffer
		printProjectShow(&show, daemon.ProjectsShowResult{Project: tc.proj})
		fields := strings.Fields(projectLine(show.String(), "matrix_pin"))
		if len(fields) != 2 || fields[1] != tc.want {
			t.Errorf("projects show of %s has matrix_pin row %v, want %q:\n%s", tc.name, fields, tc.want, show.String())
		}
	}
}
