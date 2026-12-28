// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

// S1428, adj 1421: the round check is red when a ./ or ../ package or
// file argument of a slice Check row does not exist in a Go worktree. The line is
// in the check log and in the next fix brief, under Failed checks. Once the folder
// exists the round goes on to review.
func TestRoundCheckFailsOnAMissingCheckPath(t *testing.T) {
	const line = "Check path ./internal/ai/ does not exist in the worktree (go test ./internal/ai/)."
	h := newHarness(t, func(o *harnessOpts) {
		o.routesFor = func(P, W string) []clitest.Route {
			routes := []clitest.Route{
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W},
					Stdout: sectionsSliceJSON(t, item, [2]string{"Check", "- `go test ./internal/ai/`"})},
				// The gate's run of the slice rows reads the worktree's files (productContent).
				{Tool: "git", Args: []string{"-C", W, "ls-files", "--cached", "--others", "--exclude-standard", "-z"}, Stdout: "go.mod\u0000internal/ai/ai.go\u0000"},
			}
			return append(routes, presentWorktreeRoutes(P, W)...)
		}
	})
	writeFile(t, filepath.Join(h.W, "go.mod"), "module github.com/x/y\n\ngo 1.27\n")
	h.runner.script = func(req Request, n int) (Result, error) {
		if req.Role == RoleImplementer && req.Round == 2 {
			writeFile(t, filepath.Join(h.W, "internal", "ai", "ai.go"), "package ai\n")
		}
		return Result{}, nil
	}
	rec := requireState(t, h.start(), runrec.StateAwaitingApproval)
	if got, want := h.runner.roles(), []string{"implementer-1", "implementer-2", "reviewer-2", "gate-2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("role rounds %v, want %v: no review for the round without the folder", got, want)
	}
	if len(rec.Checks) < 2 || rec.Checks[0].OK || !rec.Checks[1].OK {
		t.Fatalf("checks: %+v", rec.Checks)
	}
	if log := h.readReport(rec, "checks-1.log"); !strings.Contains(log, "\n"+line+"\n") {
		t.Errorf("the round 1 log lacks the line:\n%s", log)
	}
	if log := h.readReport(rec, "checks-2.log"); strings.Contains(log, "Check path") {
		t.Errorf("the round 2 log names a path:\n%s", log)
	}
	if brief := h.runner.requests()[1].Brief; !strings.Contains(brief, "Failed checks:\n"+line) {
		t.Errorf("the fix brief lacks the line under Failed checks:\n%.3000s", brief)
	}
}

// S1428 (adj 1421): the paths a Check row names that the worktree lacks. A row
// is read from the project folder, from the -C folder of a go command, and each
// row is judged in the worktree's Go module only.
func TestMissingCheckPaths(t *testing.T) {
	cases := []struct {
		name    string
		check   string   // the Check section body
		exist   []string // worktree files; their folders exist too
		sub     string   // the project folder in the worktree, "" for the root
		noGoMod bool
		want    []missingCheckPath
	}{
		{
			name:  "go test, vet, build, run and gofmt rows",
			check: "- `go test ./t/`\n- `go vet ./v/`\n- `go build ./b/`\n- `go run ./r/`\n- `gofmt -l ./f/x.go`",
			want: []missingCheckPath{
				{"./t/", "go test ./t/"}, {"./v/", "go vet ./v/"}, {"./b/", "go build ./b/"},
				{"./r/", "go run ./r/"}, {"./f/x.go", "gofmt -l ./f/x.go"},
			},
		},
		{
			name:  "a folder before /...",
			check: "- `go test ./pkg/...`",
			want:  []missingCheckPath{{"./pkg", "go test ./pkg/..."}},
		},
		{
			name:  "a ../ path inside the worktree",
			check: "- `go test ../other/`",
			exist: []string{"sub/x.go"},
			sub:   "sub",
			want:  []missingCheckPath{{"../other/", "go test ../other/"}},
		},
		{
			name:  "a path read from the -C folder",
			check: "- `go -C sub test ./pkg/`",
			exist: []string{"sub/x.go", "pkg/x.go"},
			want:  []missingCheckPath{{"./pkg/", "go -C sub test ./pkg/"}},
		},
		{
			name:  "a -C folder after the subcommand, as the first flag, is read",
			check: "- `go test -C sub ./pkg/`\n- `go vet -C=sub ./pkg/`",
			exist: []string{"sub/pkg/x.go"},
		},
		{
			name:  "a -C folder after the subcommand is the base of the paths",
			check: "- `go test -C sub ./pkg/`",
			exist: []string{"pkg/x.go", "sub/x.go"},
			want:  []missingCheckPath{{"./pkg/", "go test -C sub ./pkg/"}},
		},
		{
			name:  "a chain with a refused part still reads its other part",
			check: "- `go run /ext/x && go test ./nope/`\n- `go test ./nope2/ && go run /ext/x`",
			want: []missingCheckPath{
				{"./nope/", "go test ./nope/"}, {"./nope2/", "go test ./nope2/"},
			},
		},
		{
			name:  "a row or chain part refused for a redirect is still read, not its target",
			check: "- `go test ./nope/ 2>&1 && go run /ext/x`\n- `go test ./nope2/ > ./out/x.txt`",
			want: []missingCheckPath{
				{"./nope/", "go test ./nope/ 2>&1"}, {"./nope2/", "go test ./nope2/ > ./out/x.txt"},
			},
		},
		{
			name:  "a chain line that expects another exit is not read",
			check: "- `go test ./nope/ && go vet ./nope2/` exits 1.",
		},
		{
			name:  "a row refused for an outside path or a pipe is still read",
			check: "- `go run ./cmd/missing /ext/ref`\n- `go test ./gone/ | rg ok`",
			want: []missingCheckPath{
				{"./cmd/missing", "go run ./cmd/missing /ext/ref"}, {"./gone/", "go test ./gone/ | rg ok"},
			},
		},
		{
			name:  "a project in a subfolder reads from its folder",
			check: "- `go test ./other/`",
			exist: []string{"sub/x.go", "other/x.go"},
			sub:   "sub",
			want:  []missingCheckPath{{"./other/", "go test ./other/"}},
		},
		{
			name:  "a path in one part of an && chain",
			check: "- `go vet ./fine/ && go test ./chain/`",
			exist: []string{"fine/x.go"},
			want:  []missingCheckPath{{"./chain/", "go test ./chain/"}},
		},
		{
			name:  "a row that must print nothing",
			check: "- `gofmt -l ./nofmt/` prints nothing.",
			want:  []missingCheckPath{{"./nofmt/", "gofmt -l ./nofmt/"}},
		},
		{
			name:  "a path named by two rows is reported once",
			check: "- `go test ./dup/`\n- `go vet ./dup/`",
			want:  []missingCheckPath{{"./dup/", "go test ./dup/"}},
		},
		{
			name:  "go run reads a run of .go files and stops",
			check: "- `go run ./fine.go ./nofile.go ./stop/`",
			exist: []string{"fine.go"},
			want:  []missingCheckPath{{"./nofile.go", "go run ./fine.go ./nofile.go ./stop/"}},
		},
		{
			name:  "an existing path, and ./... and a folder that exists before /...",
			check: "- `go test ./fine/`\n- `go test ./...`\n- `go test ./fine/...`\n- `go test ./a...b/`",
			exist: []string{"fine/x.go"},
		},
		{
			name:  "a row that expects a nonzero exit or another exit number",
			check: "- `go test ./a/` exits nonzero.\n- `go test ./b/` exits 1.",
		},
		{
			name:  "the value of -run, -coverprofile or -o",
			check: "- `go test -run ./nope/ -coverprofile ./cov.out -o ./bin/x ./fine/`",
			exist: []string{"fine/x.go"},
		},
		{
			name:  "the arguments after a go run package or after -args",
			check: "- `go run ./fine/ ./arg/`\n- `go test ./fine/ -args ./arg/`",
			exist: []string{"fine/x.go"},
		},
		{
			name:  "a path argument of another command",
			check: "- `cat ./nope/x.txt`",
		},
		{
			name:  "an argument without ./ or ../",
			check: "- `go test nope/`",
		},
		{
			name:  "a path that resolves outside the worktree",
			check: "- `go -C .. test ../x/`",
			sub:   "sub",
			exist: []string{"sub/x.go"},
		},
		{
			name:    "a worktree without a go.mod",
			check:   "- `go test ./nope/`",
			noGoMod: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			W := t.TempDir()
			if !tc.noGoMod {
				writeFile(t, filepath.Join(W, "go.mod"), "module x\n\ngo 1.27\n")
			}
			for _, p := range tc.exist {
				writeFile(t, filepath.Join(W, p), "x\n")
			}
			dir := W
			if tc.sub != "" {
				dir = filepath.Join(W, tc.sub)
			}
			raw := sectionsSliceJSON(t, "S1428", [2]string{"Check", tc.check})
			if got := missingCheckPaths(raw, W, dir); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("missingCheckPaths = %v, want %v", got, tc.want)
			}
		})
	}
}
