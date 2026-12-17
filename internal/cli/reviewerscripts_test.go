// SPDX-License-Identifier: GPL-3.0-or-later

package cli

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/registry"
)

// S1123 (adj 1266): projects set --reviewer-scripts sends the trimmed list, and
// an empty value clears it; projects show prints the reviewer_scripts row after
// notify_command; the usage text names the flag.
func TestProjectsReviewerScripts(t *testing.T) {
	w := newWorld(t, stubSource{}, registry.Project{Name: "keep", Path: "/p/keep"})
	code, stdout, stderr := run(t, w.app, "projects", "set", "keep", "--reviewer-scripts", "a.py, b/c.py")
	if code != ExitOK || stdout != "updated keep: reviewer_scripts=\"a.py,b/c.py\"\n" {
		t.Fatalf("set: exit %d stdout %q stderr %s", code, stdout, stderr)
	}
	saved, err := registry.Load(w.regPath)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(saved.Projects[0].ReviewerScripts, []string{"a.py", "b/c.py"}) {
		t.Fatalf("saved reviewer_scripts: %q", saved.Projects[0].ReviewerScripts)
	}
	code, stdout, stderr = run(t, w.app, "projects", "set", "keep", "--reviewer-scripts", "")
	if code != ExitOK || stdout != "updated keep: reviewer_scripts=unset\n" {
		t.Fatalf("clear: exit %d stdout %q stderr %s", code, stdout, stderr)
	}
	saved, err = registry.Load(w.regPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Projects[0].ReviewerScripts) != 0 {
		t.Fatalf("clear left reviewer_scripts: %q", saved.Projects[0].ReviewerScripts)
	}
	code, _, stderr = run(t, w.app, "projects", "set", "keep")
	if code != ExitUsage || !strings.Contains(stderr, "--reviewer-scripts") {
		t.Fatalf("no field flag: exit %d: %q", code, stderr)
	}

	for _, tc := range []struct {
		name  string
		value []string
		want  string
	}{
		{"set", []string{"a.py", "b/c.py"}, "reviewer_scripts a.py,b/c.py"},
		{"unset", nil, "reviewer_scripts unset"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := showFixture
			res.Project.ReviewerScripts = tc.value
			code, stdout, stderr := run(t, showApp(t, res, nil), "projects", "show", "ork")
			if code != ExitOK || stderr != "" {
				t.Fatalf("exit %d, stderr %q", code, stderr)
			}
			block := showBlock(t, stdout, "ork (projects.json)")
			at := slices.IndexFunc(block, func(l string) bool { return strings.HasPrefix(l, "notify_command") })
			if at < 0 || at+1 >= len(block) || block[at+1] != tc.want {
				t.Errorf("want %q immediately after notify_command, got %q", tc.want, block)
			}
		})
	}

	code, stdout, stderr = run(t, w.app, "help", "projects")
	if code != ExitOK || !strings.Contains(stdout, "[--reviewer-scripts A,B]") {
		t.Fatalf("usage text: exit %d, stdout %q, stderr %s", code, stdout, stderr)
	}
}
