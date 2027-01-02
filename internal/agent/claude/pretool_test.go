// SPDX-License-Identifier: GPL-3.0-or-later

package claude

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/roles"
)

func TestApprovalAllowsRemovingAFileInTheWorktree(t *testing.T) {
	for _, preset := range engine.PresetNames() {
		allow, _ := engine.ImplementerPreset(preset, "")
		root := t.TempDir()
		for _, command := range []string{"git rm cmd/ork/start_unix.go", "rm tests/x.py.tail", "git -C " + root + " rm f", "rm -f x", "rm -- -report"} {
			t.Run(preset+"/"+command, func(t *testing.T) {
				got := (ApprovalPolicy{Worktree: root, Allowlist: allow}).Evaluate(ToolCall{ToolName: "Bash", CWD: root, ToolInput: json.RawMessage(`{"command":` + strconvQuote(command) + `}`)})
				if got.Decision != "allow" {
					t.Fatalf("%s: %+v, want allow", command, got)
				}
			})
		}
	}
}

// S1417 (adj 1010, temp-home): the hook allows the go run entry of an
// implementer, with HOME and the XDG dirs set to the role's temp dir; the form
// without the prefix still asks, a redirect is a shell write (adj 998) and a
// HOME outside the permitted dirs is an outside path. The entry is a literal:
// this package's policy reads the allowlist as the runner sends it.
func TestApprovalAllowsTheGoRunForm(t *testing.T) {
	root, tmp := t.TempDir(), t.TempDir()
	fill := strings.NewReplacer("TMP", tmp, "ROOT", root).Replace
	p := ApprovalPolicy{Worktree: root, TMPDir: tmp, Role: "implementer", Allowlist: []string{
		fill("Bash(HOME=TMP XDG_CONFIG_HOME=TMP XDG_STATE_HOME=TMP go -C ROOT run ./cmd/*)"),
	}}
	prefixed := fill("HOME=TMP XDG_CONFIG_HOME=TMP XDG_STATE_HOME=TMP go -C ROOT run ./cmd/ork status")
	for _, tc := range []struct {
		name, command string
		want          Approval
	}{
		{"prefixed", prefixed, Approval{"allow", "role allowlist"}},
		{"no prefix", fill("go -C ROOT run ./cmd/ork status"), Approval{"ask", "call is not covered by the role allowlist"}},
		{"redirect", prefixed + " > out.txt", Approval{"deny", "edit files with the Edit tool only: Read the lines, then Edit them; a shell write (sed -i, perl -i, a > or >> redirect, tee, python -c) is denied"}},
		{"HOME outside", strings.Replace(prefixed, "HOME="+tmp, "HOME=/elsewhere", 1), Approval{"deny", `Bash token "HOME=/elsewhere" is outside worktree ` + root + ` and its permitted directories; to run the worktree CLI, set HOME as this allowed form does, with * replaced by the program and its arguments; set no GOMODCACHE or GOCACHE, your environment already names the real caches: ` + fill("HOME=TMP XDG_CONFIG_HOME=TMP XDG_STATE_HOME=TMP go -C ROOT run ./cmd/*")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := p.Evaluate(ToolCall{ToolName: "Bash", CWD: root, ToolInput: json.RawMessage(`{"command":` + strconvQuote(tc.command) + `}`)})
			if got != tc.want {
				t.Errorf("%q: %+v, want %+v", tc.command, got, tc.want)
			}
		})
	}
}

// S1914: a denied go run with HOME outside the permitted directories gets
// the allowed form named, from the role's own allowlist entry; other denials
// keep the base reason only.
func TestApprovalGoRunHomeDenialNamesTheAllowedForm(t *testing.T) {
	w, tmp := t.TempDir(), t.TempDir()
	impl := "Bash(HOME=" + tmp + " XDG_CONFIG_HOME=" + tmp + " XDG_STATE_HOME=" + tmp + " go -C " + w + " run ./cmd/*)"
	reviewer := "Bash(HOME=" + tmp + " XDG_CONFIG_HOME=" + tmp + " XDG_STATE_HOME=" + tmp + " go -C " + w + " run ./cmd/* --root " + tmp + ")"
	hint := func(entry string) string {
		return `; to run the worktree CLI, set HOME as this allowed form does, with * replaced by the program and its arguments; set no GOMODCACHE or GOCACHE, your environment already names the real caches: ` + strings.TrimSuffix(strings.TrimPrefix(entry, "Bash("), ")")
	}
	base := `Bash token "HOME=/nonexistent/home" is outside worktree ` + w + " and its permitted directories"
	for _, tc := range []struct {
		name      string
		allowlist []string
		pathsOnly bool
		command   string
		want      Approval
	}{
		{"implementer", []string{impl}, false, "HOME=/nonexistent/home go run ./cmd/slicer check", Approval{"deny", base + hint(impl)}},
		{"reviewer", []string{reviewer}, false, "HOME=/nonexistent/home go -C " + w + " run ./cmd/slicer check", Approval{"deny", base + hint(reviewer)}},
		{"paths only", []string{impl}, true, "HOME=/nonexistent/home go run ./cmd/slicer check", Approval{"deny", base + hint(impl)}},
		{"not a go run", []string{impl}, false, "HOME=/nonexistent/home go test ./...", Approval{"deny", base}},
		{"no HOME", []string{impl}, false, "ls /nonexistent/home", Approval{"deny", `Bash token "/nonexistent/home" is outside worktree ` + w + " and its permitted directories"}},
		{"no go run form", []string{"Bash(go test *)"}, false, "HOME=/nonexistent/home go run ./cmd/slicer check", Approval{"deny", base}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := ApprovalPolicy{Worktree: w, TMPDir: tmp, Allowlist: tc.allowlist, PathsOnly: tc.pathsOnly}
			got := p.Evaluate(ToolCall{ToolName: "Bash", CWD: w, ToolInput: json.RawMessage(`{"command":` + strconvQuote(tc.command) + `}`)})
			if got != tc.want {
				t.Errorf("%q: %+v, want %+v", tc.command, got, tc.want)
			}
		})
	}
}

// TestEvaluateExactEntryMatchesFullArgv (S1781): a literal Bash entry with no
// `*` matches the full argv, flags included, and no other argv.
// ork:passes-on-base
func TestEvaluateExactEntryMatchesFullArgv(t *testing.T) {
	w := t.TempDir()
	p := ApprovalPolicy{Worktree: w, Allowlist: []string{fmt.Sprintf("Bash(slicer refs S1 --root %s)", w)}}
	for _, tc := range []struct {
		command string
		allowed bool
	}{
		{fmt.Sprintf("slicer refs S1 --root %s", w), true},
		{fmt.Sprintf("slicer refs S1 --root %s --fix", w), false},
		{fmt.Sprintf("slicer refs S2 --root %s", w), false},
		{fmt.Sprintf("slicer refs --root %s S1", w), false},
	} {
		t.Run(tc.command, func(t *testing.T) {
			got := p.Evaluate(ToolCall{ToolName: "Bash", CWD: w, ToolInput: json.RawMessage(`{"command":` + strconvQuote(tc.command) + `}`)})
			if (got.Decision == "allow") != tc.allowed {
				t.Errorf("%q: %+v, want allowed %v", tc.command, got, tc.allowed)
			}
		})
	}
}

// The run's reference copies may be read, never changed (S1223, adj 959):
// Read, Grep and Glob under RefsDir pass the outside check; Edit, Write, a
// Bash token and the tool cwd under it are still outside the worktree.
func TestApprovalPolicyRefsDirAllowsReadsOnly(t *testing.T) {
	root, refs := t.TempDir(), t.TempDir()
	file := filepath.Join(refs, "python-ref", "ids.py")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("x = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(filepath.Dir(refs), "other.py")
	allow := []string{"Read", "Grep", "Glob", "Edit", "Write", "Bash(cat *)"}
	for _, tc := range []struct {
		name, tool, input, cwd string
		refs                   bool
		paths                  bool
		want, reason           string
	}{
		{"read", "Read", `{"file_path":` + strconvQuote(file) + `}`, "", true, false, "allow", ""},
		{"read with limit", "Read", `{"file_path":` + strconvQuote(file) + `,"limit":10}`, "", true, false, "allow", ""},
		{"grep", "Grep", `{"pattern":"x","path":` + strconvQuote(refs) + `}`, "", true, false, "allow", ""},
		{"glob path", "Glob", `{"pattern":"**/*.py","path":` + strconvQuote(refs) + `}`, "", true, false, "allow", ""},
		{"glob pattern", "Glob", `{"pattern":` + strconvQuote(refs+"/**/*.py") + `}`, "", true, false, "allow", ""},
		{"cloud hook read", "Read", `{"file_path":` + strconvQuote(file) + `}`, "", true, true, DecisionDefer, ""},
		{"edit", "Edit", `{"file_path":` + strconvQuote(file) + `}`, "", true, false, "deny", "outside worktree"},
		{"write", "Write", `{"file_path":` + strconvQuote(file) + `}`, "", true, false, "deny", "outside worktree"},
		{"cloud hook write", "Write", `{"file_path":` + strconvQuote(file) + `}`, "", true, true, "deny", "outside worktree"},
		{"bash token", "Bash", `{"command":` + strconvQuote("cat "+file) + `}`, "", true, false, "deny", "outside worktree"},
		{"cwd", "Read", `{"file_path":` + strconvQuote(file) + `}`, refs, true, false, "deny", "tool cwd is outside"},
		{"read beside refs", "Read", `{"file_path":` + strconvQuote(other) + `}`, "", true, false, "deny", "outside worktree"},
		{"read without RefsDir", "Read", `{"file_path":` + strconvQuote(file) + `}`, "", false, false, "deny", "outside worktree"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := ApprovalPolicy{Worktree: root, Allowlist: allow, PathsOnly: tc.paths}
			if tc.refs {
				p.RefsDir = refs
			}
			got := p.Evaluate(ToolCall{ToolName: tc.tool, CWD: tc.cwd, ToolInput: json.RawMessage(tc.input)})
			if got.Decision != tc.want || !strings.Contains(got.Reason, tc.reason) {
				t.Fatalf("%+v, want %s with %q", got, tc.want, tc.reason)
			}
		})
	}
}

// TestApprovalExactEntryListsRefsDirs (S1262, adj 1328): an exact `ls` entry for
// the refs dir or a directory directly under it lets a Bash word name that dir.
// Flags, a deeper path, a second command, a file and an exact entry of another
// command stay denied, and the entry needs RefsDir.
func TestApprovalExactEntryListsRefsDirs(t *testing.T) {
	root, refs, other := t.TempDir(), t.TempDir(), t.TempDir()
	pyref, src := filepath.Join(refs, "python-ref"), filepath.Join(refs, "python-ref", "src")
	ids := filepath.Join(pyref, "ids.py")
	if err := os.MkdirAll(src, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ids, []byte("x = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	exact := []string{"Bash(ls " + refs + ")", "Bash(ls " + pyref + ")", "Bash(cat " + ids + ")"}
	allow := append([]string{"Bash(ls*)"}, exact...)
	type tc struct {
		name, command string
		refs, allowed bool
		allow         []string
		reason        string
	}
	cases := []tc{
		{"ls of the refs dir", "ls " + refs, true, true, allow, "role allowlist"},
		{"ls of python-ref", "ls " + pyref, true, true, allow, "role allowlist"},
		{"ls -la of the refs dir", "ls -la " + refs, true, false, allow, "outside worktree"},
		{"ls of python-ref/src", "ls " + src, true, false, allow, "outside worktree"},
		{"ls beside the refs dir", "ls " + other, true, false, allow, "outside worktree"},
		{"ls of python-ref and a second command", "ls " + pyref + " && echo done", true, false, allow, "outside worktree"},
		{"exact cat of a refs file", "cat " + ids, true, false, allow, "outside worktree"},
		{"ls of python-ref without RefsDir", "ls " + pyref, false, false, allow, "outside worktree"},
		{"ls of python-ref with no exact entry", "ls " + pyref, true, false, []string{"Bash(ls*)"}, "outside worktree"},
	}
	for _, c := range cases {
		for _, paths := range []bool{false, true} {
			mode := "local"
			if paths {
				mode = "cloud"
			}
			t.Run(mode+" "+c.name, func(t *testing.T) {
				p := ApprovalPolicy{Worktree: root, Allowlist: c.allow, PathsOnly: paths}
				if c.refs {
					p.RefsDir = refs
				}
				want := "deny"
				if c.allowed {
					want = "allow"
					if paths {
						want = DecisionDefer
					}
				}
				got := p.Evaluate(ToolCall{ToolName: "Bash", CWD: root, ToolInput: json.RawMessage(`{"command":` + strconvQuote(c.command) + `}`)})
				if got.Decision != want || (want != DecisionDefer && !strings.Contains(got.Reason, c.reason)) {
					t.Fatalf("%q: %+v, want %s with %q", c.command, got, want, c.reason)
				}
			})
		}
	}
}

// The paths a slice cites may be read, never changed (adj 1029): a cited file
// itself, anything under a cited dir, and the directory of a cited file, which
// the read tools reach as --add-dir does (adj 1243). A Bash word may name one
// only in a command that is an exact allowlist entry.
func TestApprovalPolicyCitedPathsAllowsReadsOnly(t *testing.T) {
	root, dir, other, home := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	under := filepath.Join(dir, "docs", "a.md")
	file, sibling := filepath.Join(other, "f.md"), filepath.Join(other, "g.md")
	sub, above := filepath.Join(other, "sub", "h.md"), filepath.Join(filepath.Dir(other), "above.md")
	secret := filepath.Join(home, ".ssh", "id_ed25519")
	linkDir, targetDir := t.TempDir(), t.TempDir()
	target, link := filepath.Join(targetDir, "t.md"), filepath.Join(linkDir, "link.md")
	beside, beyond := filepath.Join(linkDir, "beside.md"), filepath.Join(targetDir, "beyond.md")
	for _, path := range []string{under, file, sibling, sub, above, secret, target, beside, beyond} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	exact := "SIB_SRC=" + dir + " go test ./x"
	escape, otherEscape := filepath.Join(dir, "escape"), filepath.Join(other, "escape")
	for _, path := range []string{escape, otherEscape} {
		if err := os.Symlink(secret, path); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	relative, err := filepath.Rel(root, under)
	if err != nil {
		t.Fatal(err)
	}
	allow := []string{"Read", "Grep", "Glob", "Edit", "Write", "Bash(cat *)", "Bash(cat " + sibling + ")", "Bash(" + exact + ")", "Bash(go test*)"}
	input := func(key, value string) string { return `{"` + key + `":` + strconvQuote(value) + `}` }
	type tc struct {
		name, tool, input    string
		local, cloud, reason string
	}
	read := func(name, tool, in string) tc { return tc{name, tool, in, "allow", DecisionDefer, ""} }
	denied := func(name, tool, in, reason string) tc { return tc{name, tool, in, "deny", "deny", reason} }
	cases := []tc{
		read("read under the dir", "Read", input("file_path", under)),
		read("read the file", "Read", input("file_path", file)),
		read("grep the dir", "Grep", `{"pattern":"x","path":`+strconvQuote(dir)+`}`),
		read("grep the file", "Grep", `{"pattern":"x","path":`+strconvQuote(file)+`}`),
		read("glob path", "Glob", `{"pattern":"**/*.md","path":`+strconvQuote(dir)+`}`),
		read("glob pattern", "Glob", input("pattern", dir+"/**/*.md")),
		read("glob the file", "Glob", input("pattern", file)),
		read("relative read under the dir", "Read", input("file_path", relative)),
		read("read beside the file", "Read", input("file_path", sibling)),
		read("read in a subdir of the file's dir", "Read", input("file_path", sub)),
		read("grep the file's dir", "Grep", `{"pattern":"x","path":`+strconvQuote(other)+`}`),
		read("glob the file's dir", "Glob", input("pattern", other+"/**/*.md")),
		read("read the link", "Read", input("file_path", link)),
		read("read beside the link", "Read", input("file_path", beside)),
		denied("read a link out of the dir", "Read", input("file_path", escape), "outside worktree"),
		denied("read a link out of the file's dir", "Read", input("file_path", otherEscape), "outside worktree"),
		denied("read one level above the file's dir", "Read", input("file_path", above), "outside worktree"),
		denied("read beside the link's target", "Read", input("file_path", beyond), "outside worktree"),
		denied("edit under the dir", "Edit", input("file_path", under), "outside worktree"),
		denied("edit the file", "Edit", input("file_path", file), "outside worktree"),
		denied("edit beside the file", "Edit", input("file_path", sibling), "outside worktree"),
		denied("write under the dir", "Write", input("file_path", under), "outside worktree"),
		denied("write the file", "Write", input("file_path", file), "outside worktree"),
		denied("write beside the file", "Write", input("file_path", sibling), "outside worktree"),
		denied("cat the file", "Bash", input("command", "cat "+file), "outside worktree"),
		denied("cat beside the file", "Bash", input("command", "cat "+sibling), "outside worktree"),
		read("exact entry", "Bash", input("command", exact)),
		denied("one more word", "Bash", input("command", exact+" -v"), "outside worktree"),
		denied("read a secret", "Read", input("file_path", secret), "outside worktree"),
		{"cat a home secret", "Bash", input("command", "cat ~/.ssh/id_ed25519"), "deny", DecisionDefer, ""},
	}
	for _, tc := range cases {
		for _, paths := range []bool{false, true} {
			want, mode := tc.local, "local"
			if paths {
				want, mode = tc.cloud, "cloud"
			}
			t.Run(mode+" "+tc.name, func(t *testing.T) {
				p := ApprovalPolicy{Worktree: root, CitedPaths: []string{dir, file, link}, Allowlist: allow, PathsOnly: paths}
				if tc.name == "cat a home secret" {
					p.Allowlist = []string{"Read"}
				}
				got := p.Evaluate(ToolCall{ToolName: tc.tool, ToolInput: json.RawMessage(tc.input)})
				if got.Decision != want || !strings.Contains(got.Reason, tc.reason) {
					t.Fatalf("%+v, want %s with %q", got, want, tc.reason)
				}
				if tc.name == "cat a home secret" && !paths && got.Reason != homeReason {
					t.Fatalf("%+v, want homeReason", got)
				}
			})
		}
	}
}

// refsAPIFixture builds a worktree, a refs dir with python-ref/ids.py, and a file
// beside the refs dir (S1111, adj 988).
func refsAPIFixture(t *testing.T) (root, refs, file, other string) {
	t.Helper()
	root, refs = t.TempDir(), t.TempDir()
	file = filepath.Join(refs, "python-ref", "ids.py")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("def parse():\n    pass\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return root, refs, file, filepath.Join(filepath.Dir(refs), "other.py")
}

// A reviewer may run its own Python script with the temp-dir grant (adj 1268):
// the refs dir and the cited paths may be named as its arguments, as a plain
// word or after =. The script must sit in the temp dir with no `..`, the
// command must be one simple command starting python3 -I, and without the
// grant a refs argument is still outside.
func TestApprovalPolicyTempPythonAllowsRefsAndCitedArguments(t *testing.T) {
	root, tmp, refs, cited, other := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	grant := "Bash(python3 -I " + tmp + "/*)"
	script := filepath.Join(tmp, "codes.py")
	refArg := filepath.Join(refs, "ids.py")
	citedArg := filepath.Join(cited, "a.md")
	otherArg := filepath.Join(other, "x.txt")
	for _, tc := range []struct {
		name, command string
		grant         bool
		want          string
	}{
		{"script alone", "python3 -I " + script, true, "allow"},
		{"refs word", "python3 -I " + script + " " + refArg, true, "allow"},
		{"refs after =", "python3 -I " + script + " --in=" + refArg, true, "allow"},
		{"cited word", "python3 -I " + script + " " + citedArg, true, "allow"},
		{"cited after =", "python3 -I " + script + " --in=" + citedArg, true, "allow"},
		{"other path", "python3 -I " + script + " " + otherArg, true, "deny"},
		{"script outside the temp dir", "python3 -I " + other + "/codes.py " + refArg, true, "deny"},
		{"script in the worktree", "python3 -I " + filepath.Join(root, "codes.py") + " " + refArg, true, "deny"},
		{"script reached with ..", "python3 -I " + tmp + "/sub/../codes.py " + refArg, true, "deny"},
		{"script with .. and no argument", "python3 -I " + tmp + "/sub/../codes.py", true, "deny"},
		{"no -I, script in the third word", "python3 " + refArg + " " + script, true, "deny"},
		{"other program", "perl -I " + script + " " + refArg, true, "deny"},
		{"compound", "python3 -I " + script + " " + refArg + " && cat " + refArg, true, "deny"},
		{"no grant", "python3 -I " + script + " " + refArg, false, "deny"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := ApprovalPolicy{Worktree: root, TMPDir: tmp, RefsDir: refs, CitedPaths: []string{cited}}
			if tc.grant {
				p.Allowlist = []string{grant}
			}
			got := p.Evaluate(ToolCall{ToolName: "Bash", CWD: root, ToolInput: json.RawMessage(`{"command":` + strconvQuote(tc.command) + `}`)})
			if got.Decision != tc.want {
				t.Fatalf("%q: %+v, want %s", tc.command, got, tc.want)
			}
		})
	}
}

// TestApprovalAllowsOrkAPIOnRefsDir checks that ork api outline, sym and refs
// may name a path under the refs dir (S1111, adj 988).
func TestApprovalAllowsOrkAPIOnRefsDir(t *testing.T) {
	root, refs, file, _ := refsAPIFixture(t)
	allow := []string{"Read", "Bash(ork api *)", "Bash(cat *)"}
	for _, tc := range []struct {
		name, command string
		paths         bool
		want          string
	}{
		{"outline", "ork api outline " + file, false, "allow"},
		{"sym", "ork api sym parse " + filepath.Join(refs, "python-ref"), false, "allow"},
		{"refs", "ork api refs Draw " + refs, false, "allow"},
		{"cloud hook outline", "ork api outline " + file, true, DecisionDefer},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := ApprovalPolicy{Worktree: root, RefsDir: refs, Allowlist: allow, PathsOnly: tc.paths}
			got := p.Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote(tc.command) + `}`)})
			if got.Decision != tc.want {
				t.Fatalf("%+v, want %s", got, tc.want)
			}
			if tc.want == "allow" && got.Reason != "role allowlist" {
				t.Fatalf("%+v, want reason role allowlist", got)
			}
		})
	}
}

// TestApprovalOrkAPIRefsGuards checks that the refs grant covers nothing else
// (S1111, adj 988).
// ork:passes-on-base
func TestApprovalOrkAPIRefsGuards(t *testing.T) {
	root, refs, file, other := refsAPIFixture(t)
	allow := []string{"Read", "Bash(ork api *)", "Bash(cat *)"}
	for _, tc := range []struct {
		name, command string
		refs          bool
	}{
		{"no RefsDir", "ork api outline " + file, false},
		{"beside refs", "ork api outline " + other, true},
		{"spec", "ork api spec S1 " + file, true},
		{"compound", "ork api outline " + file + " && cat " + file, true},
		{"cat", "cat " + file, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := ApprovalPolicy{Worktree: root, Allowlist: allow}
			if tc.refs {
				p.RefsDir = refs
			}
			got := p.Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote(tc.command) + `}`)})
			if got.Decision != "deny" || !strings.Contains(got.Reason, "outside worktree") {
				t.Fatalf("%+v, want deny outside worktree", got)
			}
		})
	}
}

// citedAPIFixture is a worktree, a cited file and a cited dir outside it, and a
// sibling of the cited file (S1135, adj 1273).
func citedAPIFixture(t *testing.T) (root, file, dir, sibling string) {
	t.Helper()
	root, outside := t.TempDir(), t.TempDir()
	file = filepath.Join(outside, "cited", "ids.py")
	dir = filepath.Join(outside, "lib")
	sibling = filepath.Join(outside, "cited", "other.py")
	for _, p := range []string{file, sibling, filepath.Join(dir, "lib.go")} {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("def parse():\n    pass\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root, file, dir, sibling
}

// TestApprovalAllowsOrkAPIOnCitedPaths checks that ork api outline, sym and refs
// may name a cited file or a path under a cited dir, and that the cloud hook
// defers them (S1135, adj 1273).
func TestApprovalAllowsOrkAPIOnCitedPaths(t *testing.T) {
	root, file, dir, _ := citedAPIFixture(t)
	allow := []string{"Read", "Bash(ork api *)", "Bash(cat *)"}
	for _, tc := range []struct {
		name, command string
		paths         bool
		want          string
	}{
		{"outline", "ork api outline " + file, false, "allow"},
		{"sym", "ork api sym parse " + dir, false, "allow"},
		{"refs", "ork api refs Draw " + dir, false, "allow"},
		{"cloud hook outline", "ork api outline " + file, true, DecisionDefer},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := ApprovalPolicy{Worktree: root, CitedPaths: []string{file, dir}, Allowlist: allow, PathsOnly: tc.paths}
			got := p.Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote(tc.command) + `}`)})
			if got.Decision != tc.want {
				t.Fatalf("%+v, want %s", got, tc.want)
			}
			if tc.want == "allow" && got.Reason != "role allowlist" {
				t.Fatalf("%+v, want reason role allowlist", got)
			}
		})
	}
}

// TestApprovalOrkAPICitedGuards checks that the cited paths grant nothing else:
// a sibling of a cited file, a cited path under ork api spec, a compound
// command and cat of a cited file are all denied (S1135, adj 1273).
// ork:passes-on-base
func TestApprovalOrkAPICitedGuards(t *testing.T) {
	root, file, dir, sibling := citedAPIFixture(t)
	allow := []string{"Read", "Bash(ork api *)", "Bash(cat *)"}
	for _, tc := range []struct{ name, command string }{
		{"sibling", "ork api outline " + sibling},
		{"spec", "ork api spec S1 " + file},
		{"compound", "ork api outline " + file + " && cat " + file},
		{"cat", "cat " + file},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := ApprovalPolicy{Worktree: root, CitedPaths: []string{file, dir}, Allowlist: allow}
			got := p.Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote(tc.command) + `}`)})
			if got.Decision != "deny" || !strings.Contains(got.Reason, "outside worktree") {
				t.Fatalf("%+v, want deny outside worktree", got)
			}
		})
	}
}

// TestApprovalSlicerPySrcCheckLineAllowed checks the Check-line shape with the
// real SLICER_PY_SRC name: a cited slicer src directory named in the prefix is
// allowed by its exact entry with reason role allowlist. With no entry it is
// denied with the verbatim Check-line hint, and an uncited path gets no hint
// (S1356, adj 1368; S1329, adj 1358). ork:passes-on-base
func TestApprovalSlicerPySrcCheckLineAllowed(t *testing.T) {
	root, _, dir, _ := citedAPIFixture(t)
	other := t.TempDir()
	cited := []string{dir}
	citedCommand := "SLICER_PY_SRC=" + dir + " go test ./parity/ -run X"
	for _, tc := range []struct {
		name, command string
		allow         []string
		want          string
		hint          bool
	}{
		{"exact entry allowed", citedCommand, []string{"Bash(" + citedCommand + ")"}, "allow", false},
		{"cited path denied with hint", citedCommand, nil, "deny", true},
		{"uncited path no hint", "SLICER_PY_SRC=" + other + " go test ./parity/ -run X", nil, "deny", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := ApprovalPolicy{Worktree: root, CitedPaths: cited, Allowlist: tc.allow}
			got := p.Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote(tc.command) + `}`)})
			if got.Decision != tc.want {
				t.Fatalf("%+v, want %s", got, tc.want)
			}
			if tc.want == "allow" && got.Reason != "role allowlist" {
				t.Fatalf("%+v, want reason role allowlist", got)
			}
			if tc.want == "deny" && !strings.Contains(got.Reason, "outside worktree") {
				t.Fatalf("%+v, want reason outside worktree", got)
			}
			if strings.Contains(got.Reason, "Check line word for word") != tc.hint {
				t.Fatalf("%+v, want hint %v", got, tc.hint)
			}
		})
	}
	if !t.Failed() {
		t.Log("SLICER_PY_SRC check line allowed")
	}
}

func TestApprovalDeniesRemovingOutsideTheWorktree(t *testing.T) {
	for _, command := range []string{"rm ../other/file", "rm /home/x/file", "git -C /elsewhere rm f"} {
		t.Run(command, func(t *testing.T) {
			got := (ApprovalPolicy{Worktree: t.TempDir(), Allowlist: []string{"Bash(rm *)", "Bash(git -C * rm *)"}}).Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote(command) + `}`)})
			if got.Decision != "deny" || !strings.Contains(got.Reason, "outside worktree") {
				t.Fatalf("%s: %+v, want deny outside worktree", command, got)
			}
		})
	}
}

// A cloud write role runs the hook for paths and recursive rm only (owner
// answer launch.cloud-hook-scope, 2026-11-19): no owner question, no Read cap,
// no grants beyond the role allowlist.
func TestApprovalPathsOnlyKeepsCloudBehaviour(t *testing.T) {
	root := t.TempDir()
	long := filepath.Join(root, "long.go")
	if err := os.WriteFile(long, []byte(strings.Repeat("line\n", 600)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	allow, _ := engine.ImplementerPreset("go", "")
	for _, tc := range []struct {
		name, tool, input, local, cloud string
	}{
		// A call the hook does not deny is left to the CLI's own allowlist
		// (owner answer launch.cloud-hook-passthrough): "defer".
		{"Read over the cap", "Read", `{"file_path":` + strconvQuote(long) + `}`, "deny", "defer"},
		{"uncovered command", "Bash", `{"command":"make test"}`, "ask", "defer"},
		{"tool outside the allowlist", "TodoWrite", `{"todos":[]}`, "ask", "defer"},
		{"incomplete quoting", "Bash", `{"command":"git status 'x"}`, "ask", "defer"},
		// S1364, adj 998: a home-directory word denies at once on claude-local.
		{"tilde expansion", "Bash", `{"command":"git status ~/x"}`, "deny", "defer"},
		{"cat of an own file", "Bash", `{"command":"cat ` + filepath.Join(root, "go.mod") + `"}`, "allow", "defer"},
		{"ordinary removal", "Bash", `{"command":"git rm a.go"}`, "allow", "defer"},
		{"ordinary plain rm", "Bash", `{"command":"rm a.go"}`, "allow", "defer"},
		// What only an ask reached before must still be denied for a removal.
		{"recursive rm", "Bash", `{"command":"rm -rf tests"}`, "ask", "deny"},
		{"recursive rm after a file", "Bash", `{"command":"rm x -r"}`, "ask", "deny"},
		{"rm with a tilde", "Bash", `{"command":"rm ~/x"}`, "deny", "deny"},
		{"rm with a variable", "Bash", `{"command":"rm $HOME/x"}`, "deny", "deny"},
		{"rm with incomplete quoting", "Bash", `{"command":"rm 'x"}`, "ask", "deny"},
		{"git mv with a variable", "Bash", `{"command":"git mv $HOME/a b"}`, "deny", "deny"},
		{"git rm with a substitution", "Bash", `{"command":"git rm $(echo a)"}`, "ask", "deny"},
		{"compound removal", "Bash", `{"command":"rm a && rm b"}`, "ask", "deny"},
		{"outside path", "Bash", `{"command":"rm ../other/file"}`, "deny", "deny"},
		{"outside Read", "Read", `{"file_path":"/etc/hosts"}`, "deny", "deny"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			policy := ApprovalPolicy{Worktree: root, TempDir: root, Allowlist: allow, Role: "implementer"}
			call := ToolCall{ToolName: tc.tool, CWD: root, ToolInput: json.RawMessage(tc.input)}
			if got := policy.Evaluate(call); got.Decision != tc.local {
				t.Fatalf("local policy: %+v, want %s", got, tc.local)
			}
			policy.PathsOnly = true
			if got := policy.Evaluate(call); got.Decision != tc.cloud {
				t.Fatalf("paths-only policy: %+v, want %s", got, tc.cloud)
			}
		})
	}
}

func TestApprovalDeniesRecursiveRemove(t *testing.T) {
	for _, command := range []string{"rm -r dir", "rm -R dir", "rm -rf .", "rm -fr x", "rm --recursive x", "rm x -r", "rm '-fr' x", `rm -\r x`, "rm --recursive=never x"} {
		t.Run(command, func(t *testing.T) {
			got := (ApprovalPolicy{Worktree: t.TempDir(), Allowlist: []string{"Bash(rm *)"}}).Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote(command) + `}`)})
			if got.Decision == "allow" {
				t.Fatalf("%s: %+v, must not allow recursive removal", command, got)
			}
		})
	}
}

func TestApprovalRecursiveRemoveDenialNamesTheAllowedForm(t *testing.T) {
	const hint = "a recursive rm is not allowed; remove files by name with no flag, as rm FILE [FILE...] in one command, and leave build directories in place"
	for _, tc := range []struct {
		name      string
		allowlist []string
		command   string
		decision  string
		reason    string
	}{
		{"flag before file", []string{"Bash(rm *)"}, "rm -rf proto/target", "deny", hint},
		{"flag after file", []string{"Bash(rm *)"}, "rm x -r", "deny", hint},
		{"no rm grant", []string{"Read"}, "rm -rf proto/target", "deny", "a recursive rm is not allowed"},
		{"plain file removal", []string{"Bash(rm *)"}, "rm proto/target/a.o proto/target/b.o", "defer", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			policy := ApprovalPolicy{Worktree: t.TempDir(), TempDir: t.TempDir(), Allowlist: tc.allowlist, Role: "implementer", PathsOnly: true}
			got := policy.Evaluate(ToolCall{ToolName: "Bash", CWD: policy.Worktree, ToolInput: json.RawMessage(`{"command":` + strconvQuote(tc.command) + `}`)})
			if got.Decision != tc.decision || (tc.decision == "deny" && got.Reason != tc.reason) {
				t.Fatalf("%+v, want decision %q reason %q", got, tc.decision, tc.reason)
			}
		})
	}
}

// S370: the approval detail is never cut, keeps the newline that separates
// commands, and drops terminal controls.
func TestApprovalDetailIsWholeAndKeepsNewlines(t *testing.T) {
	long := strings.Repeat("x", 500)
	input, _ := json.Marshal(map[string]string{"command": "rm a\r\ncurl " + long + "\x1b[2J\x07"})
	got := (ToolCall{ToolName: "Bash", ToolInput: input}).ApprovalDetail()
	if want := "rm a\ncurl " + long + "[2J"; got != want {
		t.Errorf("detail %q, want %q", got, want)
	}
}

func TestPretoolReadLimits(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		name             string
		lines            int
		extra            string
		decision, reason string
	}{
		{"501 whole", 501, "", "deny", "501 lines"},
		{"500 whole", 500, "", "allow", ""},
		{"600 limit", 2000, `,"limit":600`, "deny", "500"},
		{"bounded range", 2000, `,"offset":1000,"limit":200`, "allow", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(root, "file")
			if err := os.WriteFile(path, []byte(strings.Repeat("line\n", tc.lines)), 0600); err != nil {
				t.Fatal(err)
			}
			input := json.RawMessage(`{"file_path":` + strconvQuote(path) + tc.extra + `}`)
			got := (ApprovalPolicy{Worktree: root, Allowlist: []string{"Read"}}).Evaluate(ToolCall{ToolName: "Read", ToolInput: input})
			if got.Decision != tc.decision {
				t.Fatalf("decision %q, want %q: %s", got.Decision, tc.decision, got.Reason)
			}
			if tc.reason != "" && (!strings.Contains(got.Reason, tc.reason) || !strings.Contains(got.Reason, "500")) {
				t.Fatalf("reason %q lacks count/500 guidance", got.Reason)
			}
		})
	}
}

// S372: the implementer's Read cap is 150 lines, with a Grep-and-window
// denial. A read-only role keeps the 500-line cap and today's denial.
func TestEvaluateLocalReadCap(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "file")
	if err := os.WriteFile(path, []byte(strings.Repeat("line\n", 2000)), 0600); err != nil {
		t.Fatal(err)
	}
	eval := func(role, extra string) Approval {
		t.Helper()
		input := json.RawMessage(`{"file_path":` + strconvQuote(path) + extra + `}`)
		return (ApprovalPolicy{Worktree: root, Role: role, Allowlist: []string{"Read"}}).Evaluate(ToolCall{ToolName: "Read", ToolInput: input})
	}
	implOver := eval("implementer", `,"limit":151`)
	if implOver.Decision != "deny" || implOver.Reason != "Read limit must be 1 to 150; run ork api outline PATH for the line ranges, then Read at most 150 lines; this file may be read with offset and limit, for example Read {\"file_path\": "+strconvQuote(path)+", \"offset\": 1, \"limit\": 150}" {
		t.Fatalf("implementer over cap = %+v", implOver)
	}
	if got := eval("implementer", `,"limit":150`); got.Decision != "allow" {
		t.Fatalf("implementer at cap = %+v, want allow", got)
	}
	if got := eval("reviewer", `,"limit":500`); got.Decision != "allow" {
		t.Fatalf("read-only at cap = %+v, want allow", got)
	}
	roOver := eval("reviewer", `,"limit":501`)
	if roOver.Decision != "deny" || roOver.Reason != "Read limit must be 1 to 500; Grep first, then Read with offset and limit (at most 500 lines); this file may be read with offset and limit, for example Read {\"file_path\": "+strconvQuote(path)+", \"offset\": 1, \"limit\": 500}" {
		t.Fatalf("read-only over cap = %+v", roOver)
	}
}

func TestEvaluateUnlimitedReadOfABigFile(t *testing.T) {
	root := t.TempDir()
	write := func(name string, n int) string {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte(strings.Repeat("line\n", n)), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	eval := func(role, path string) Approval {
		t.Helper()
		input := json.RawMessage(`{"file_path":` + strconvQuote(path) + `}`)
		return (ApprovalPolicy{Worktree: root, Role: role, Allowlist: []string{"Read"}}).Evaluate(ToolCall{ToolName: "Read", ToolInput: input})
	}
	overPath := write("over.go", 151)
	over := eval("implementer", overPath)
	if over.Decision != "deny" || over.Reason != "this file has 151 lines; run ork api outline PATH for the line ranges, then Read at most 150 lines; this file may be read with offset and limit, for example Read {\"file_path\": "+strconvQuote(overPath)+", \"offset\": 1, \"limit\": 150}" {
		t.Fatalf("implementer unbounded = %+v", over)
	}
	if got := eval("implementer", write("at.go", 150)); got.Decision != "allow" {
		t.Fatalf("implementer 150-line file = %+v, want allow", got)
	}
	if got := eval("reviewer", write("mid.go", 151)); got.Decision != "allow" {
		t.Fatalf("read-only 151-line file = %+v, want allow", got)
	}
	bigPath := write("big.go", 501)
	ro := eval("reviewer", bigPath)
	if ro.Decision != "deny" || ro.Reason != "this file has 501 lines; Grep first, then Read with offset and limit (at most 500 lines); this file may be read with offset and limit, for example Read {\"file_path\": "+strconvQuote(bigPath)+", \"offset\": 1, \"limit\": 500}" {
		t.Fatalf("read-only unbounded = %+v", ro)
	}
}

func TestEvaluateAllowsOrkAPIInTheWorktree(t *testing.T) {
	root := t.TempDir()
	p := ApprovalPolicy{Worktree: root, Allowlist: []string{"Bash(ork api *)"}}
	eval := func(command string) Approval {
		t.Helper()
		return p.Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote(command) + `}`)})
	}
	inside := filepath.Join(root, "internal", "a.go")
	for _, command := range []string{"ork api outline internal/a.go", "ork api outline " + inside} {
		if got := eval(command); got != (Approval{"allow", "role allowlist"}) {
			t.Fatalf("%s = %+v, want allow with role allowlist", command, got)
		}
	}
	for _, command := range []string{"ork api outline /etc/passwd", "ork api outline ../x.go"} {
		if got := eval(command); got.Decision == "allow" {
			t.Fatalf("%s = %+v, want deny", command, got)
		}
	}
	if got := eval("ork api outline a.go; rm x"); got.Decision == "allow" {
		t.Fatalf("semicolon command = %+v, want not allowed", got)
	}
}

func TestOrkAPILogTests(t *testing.T) {
	p := ApprovalPolicy{Worktree: t.TempDir()}
	for command, want := range map[string]string{
		"ork api tests -run TestX ./internal/a":         "tests ./internal/a",
		"ork api tests":                                 "tests",
		"ork api tests --json":                          "tests",
		"ork api tests -count 1 ./internal/a ./cmd/ork": "tests ./internal/a ./cmd/ork",
		"ork api worktree outline f.go":                 "worktree outline f.go",
	} {
		got := p.ReadLogEntry(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote(command) + `}`)})
		if got != want {
			t.Errorf("%s log %q, want %q", command, got, want)
		}
	}
}

// TestPreToolApiWorktreeSummary checks that ork api worktree names the
// subcommand it runs, without its flags, and that a refused subcommand or a
// nested worktree gets no summary (S1303, adj 1351).
func TestPreToolApiWorktreeSummary(t *testing.T) {
	p := ApprovalPolicy{Worktree: t.TempDir()}
	for command, want := range map[string]string{
		"ork api worktree outline --match X f.go": "worktree outline f.go",
		"ork api worktree tests":                  "",
		"ork api worktree worktree outline f.go":  "",
		"ork api worktree":                        "",
	} {
		got := p.ReadLogEntry(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote(command) + `}`)})
		if got != want {
			t.Errorf("%s log %q, want %q", command, got, want)
		}
	}
}

func TestLocalSystemPromptNamesTheHelpers(t *testing.T) {
	p := roles.LocalSystemPrompt()
	for _, name := range []string{"ork api outline", "ork api sym", "that tab is not part of the file", "ork api is a Bash command"} {
		if !strings.Contains(p, name) {
			t.Fatalf("local system prompt lacks %q", name)
		}
	}
}

func TestLocalSystemPromptNamesTheCap(t *testing.T) {
	p := roles.LocalSystemPrompt()
	for _, sentence := range []string{
		"The implementer may read at most 150 lines",
		"Grep for the symbol and Read 150 lines around it",
		"A read-only role may read at most 500 lines",
	} {
		if !strings.Contains(p, sentence) {
			t.Fatalf("local system prompt lacks %q", sentence)
		}
	}
}

// S371, *proposed*: the read log line comes from the call alone.
func TestReadLogEntry(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "short.go"), []byte(strings.Repeat("line\n", 42)), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, tool, input, want string
	}{
		{"range", "Read", `{"file_path":"a.go","offset":10,"limit":20}`, "a.go:10-29"},
		{"limit only", "Read", `{"file_path":"a.go","limit":500}`, "a.go:1-500"},
		{"absolute path in the worktree", "Read", `{"file_path":` + strconvQuote(filepath.Join(root, "x", "a.go")) + `,"limit":5}`, "x/a.go:1-5"},
		{"whole file", "Read", `{"file_path":"short.go"}`, "short.go:1-42"},
		{"whole file from an offset", "Read", `{"file_path":"short.go","offset":30}`, "short.go:30-42"},
		{"file that does not exist", "Read", `{"file_path":"new.go"}`, "new.go"},
		{"path outside the worktree", "Read", `{"file_path":"/elsewhere/a.go","limit":3}`, "/elsewhere/a.go:1-3"},
		{"grep with a path", "Grep", `{"pattern":"func Foo","path":"internal"}`, "func Foo in internal"},
		{"grep without a path", "Grep", `{"pattern":"TODO"}`, "TODO in ."},
		{"grep pattern with a newline", "Grep", `{"pattern":"a\nb","path":"."}`, "a b in ."},
		{"other tool", "Glob", `{"pattern":"*.go"}`, ""},
		{"bad input", "Read", `{`, ""},
		{"api outline", "Bash", `{"command":"ork api outline internal/a.go"}`, "outline internal/a.go"},
		{"api outline absolute", "Bash", `{"command":` + strconvQuote("ork api outline "+filepath.Join(root, "internal", "a.go")) + `}`, "outline internal/a.go"},
		{"api outline flags", "Bash", `{"command":"ork api outline internal/a.go --json --match Foo"}`, "outline internal/a.go"},
		{"api sym", "Bash", `{"command":"ork api sym ReadLogEntry"}`, "sym ReadLogEntry"},
		{"api sym path", "Bash", `{"command":"ork api sym ReadLogEntry internal/a.go"}`, "sym ReadLogEntry in internal/a.go"},
		{"api sym absolute", "Bash", `{"command":` + strconvQuote("ork api sym ReadLogEntry "+filepath.Join(root, "a.go")) + `}`, "sym ReadLogEntry in a.go"},
		{"api refs", "Bash", `{"command":"ork api refs ReadLogEntry"}`, "refs ReadLogEntry"},
		{"api refs path", "Bash", `{"command":"ork api refs ReadLogEntry internal/a.go"}`, "refs ReadLogEntry in internal/a.go"},
		{"api refs absolute", "Bash", `{"command":` + strconvQuote("ork api refs ReadLogEntry "+filepath.Join(root, "a.go")) + `}`, "refs ReadLogEntry in a.go"},
		{"api refs json", "Bash", `{"command":"ork api refs ReadLogEntry --json"}`, "refs ReadLogEntry"},
		{"api refs json path", "Bash", `{"command":"ork api refs ReadLogEntry internal/a.go --json"}`, "refs ReadLogEntry in internal/a.go"},
		{"api refs two paths", "Bash", `{"command":"ork api refs ReadLogEntry internal/a.go other.go"}`, "refs ReadLogEntry in internal/a.go"},
		{"api refs no name", "Bash", `{"command":"ork api refs"}`, ""},
		{"api refs no name json", "Bash", `{"command":"ork api refs --json"}`, ""},
		{"api spec", "Bash", `{"command":"ork api spec S10"}`, "spec S10"},
		{"api spec json", "Bash", `{"command":"ork api spec S10 --json"}`, "spec S10"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := (ApprovalPolicy{Worktree: root}).ReadLogEntry(ToolCall{ToolName: tc.tool, ToolInput: json.RawMessage(tc.input)})
			if got != tc.want {
				t.Fatalf("entry %q, want %q", got, tc.want)
			}
		})
	}
}

func strconvQuote(s string) string { b, _ := json.Marshal(s); return string(b) }

func TestEvaluateQuotedPipeIsNotAnOperator(t *testing.T) {
	root := t.TempDir()
	p := ApprovalPolicy{Worktree: root, Allowlist: []string{"Bash(go -C * test*)"}}
	for _, filter := range []string{"'TestA|TestB'", "'TestA;TestB&TestC>TestD'"} {
		got := p.Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote("go -C "+root+" test -run "+filter+" ./internal/cli") + `}`)})
		if got != (Approval{"allow", "role allowlist"}) {
			t.Errorf("filter %s = %+v, want allow with role allowlist", filter, got)
		}
	}
}

// S526: a read-only role holds the pinned go -C DIR test* entry, not a go -C *
// wildcard. The quoted -run pattern a brief shows is allowed; the unquoted one asks.
func TestEvaluateQuotedRunPatternAgainstThePinnedGoCEntry(t *testing.T) {
	root := t.TempDir()
	p := ApprovalPolicy{Worktree: root, Allowlist: []string{"Bash(go -C " + root + " test*)"}}
	eval := func(command string) Approval {
		return p.Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote(command) + `}`)})
	}
	if got := eval("go -C " + root + " test -run 'A|B' ./internal/cli"); got != (Approval{"allow", "role allowlist"}) {
		t.Errorf("quoted pattern = %+v, want allow with role allowlist", got)
	}
	if got := eval("go -C " + root + " test -run A|B ./internal/cli"); got.Decision != "ask" {
		t.Errorf("unquoted pattern = %+v, want ask", got)
	}
}

func TestEvaluateUnquotedPipeStillAsks(t *testing.T) {
	root := t.TempDir()
	p := ApprovalPolicy{Worktree: root, Allowlist: []string{"Bash(go -C * test*)"}}
	got := p.Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote("go -C "+root+" test ./... | tail -5") + `}`)})
	if got.Decision != "ask" {
		t.Fatalf("unquoted pipe = %+v, want ask", got)
	}
}

// pipePolicy is the implementer policy of the S1354 tests (adj 993): a
// worktree with a 10-line a.go and the allowlist the slice names.
func pipePolicy(t *testing.T) (ApprovalPolicy, string) {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte(strings.Repeat("line\n", 10)), 0600); err != nil {
		t.Fatal(err)
	}
	return ApprovalPolicy{Worktree: root, Role: "implementer", Allowlist: []string{"Read", "Grep", "Bash(ork api *)", "Bash(git diff*)", "Bash(git -C " + root + " log*)", "Bash(go test*)"}}, root
}

func bashCall(command string) ToolCall {
	return ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote(command) + `}`)}
}

// S1354, adj 993: a pipe of read-only stages inside the worktree that ends in a
// bounded head, tail or wc is allowed without an owner question.
func TestEvaluateReadOnlyPipeIsAllowed(t *testing.T) {
	p, root := pipePolicy(t)
	for _, command := range []string{
		"head -580 a.go | tail -20",
		"git diff | head -50",
		"cat a.go | grep -n Foo | head -n 40",
		"git -C " + root + " log --oneline | head -20",
		"ork api outline a.go | wc -l",
		"grep -n x a.go | sort | uniq | tail -150",
		"cat " + root + "/a.go | head -5",
		"cat a.go | head -n40",
		"cat a.go | tail --lines=150",
		"uniq a.go | head -5",
	} {
		if got := p.Evaluate(bashCall(command)); got != (Approval{"allow", "read-only pipe"}) {
			t.Errorf("%q = %+v, want allow with read-only pipe", command, got)
		}
	}
}

// S1354, adj 995 (uppercase-not-on-path): a later stage of one capitalized
// word that is not on PATH is read-only; any other bare word still asks.
func TestEvaluateReadOnlyPipeBareWord(t *testing.T) {
	p, _ := pipePolicy(t)
	if got := p.Evaluate(bashCall("ork api outline a.go --match NoAdj|Help|Spec")); got != (Approval{"allow", "read-only pipe"}) {
		t.Errorf("capitalized bare words = %+v, want allow with read-only pipe", got)
	}
	for _, command := range []string{
		"ork api outline a.go --match A|sh",
		"ork api outline a.go --match A|pipeStages",
		"ork api outline a.go --match A|B x",
	} {
		if got := p.Evaluate(bashCall(command)); got.Decision != "ask" {
			t.Errorf("%q = %+v, want ask", command, got)
		}
	}
	// A capitalized word found on PATH is a program, so it still asks.
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "Onpath"), []byte("#!/bin/sh\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	if got := p.Evaluate(bashCall("ork api outline a.go --match A|Onpath")); got.Decision != "ask" {
		t.Errorf("capitalized word on PATH = %+v, want ask", got)
	}
}

// S1354, adj 382: the last stage bounds the output to the role's Read cap. S1327:
// a pipe that lacks that bound is denied with the head -n N fix, not asked.
func TestEvaluateReadOnlyPipeKeepsReadCap(t *testing.T) {
	p, _ := pipePolicy(t)
	for _, command := range []string{
		"cat a.go | head -151",
		"cat a.go | tail -n +5",
		"cat a.go | head -c 9999",
		"cat a.go | grep x",
		"git diff | sort",
		"cat a.go | tail --lines=151",
		"cat a.go | head -0",
	} {
		if got := p.Evaluate(bashCall(command)); got.Decision != "deny" || !strings.Contains(got.Reason, "through head -n N") {
			t.Errorf("implementer %q = %+v, want deny through head -n N", command, got)
		}
	}
	p.Role = "reviewer"
	if got := p.Evaluate(bashCall("cat a.go | head -500")); got != (Approval{"allow", "read-only pipe"}) {
		t.Errorf("reviewer head -500 = %+v, want allow with read-only pipe", got)
	}
	if got := p.Evaluate(bashCall("cat a.go | head -501")); got.Decision != "deny" || !strings.Contains(got.Reason, "at most 500") {
		t.Errorf("reviewer head -501 = %+v, want deny at most 500", got)
	}
}

// S1327: a claude-local read-only command or pipe with no bounded last stage is
// denied with a reason to pipe it through head -n N within the Read cap, instead
// of asking the owner. A pipe already bounded within the cap is still allowed.
func TestEvaluateUnboundedReadIsDenied(t *testing.T) {
	p, _ := pipePolicy(t)
	for _, command := range []string{"grep -rn x internal", "cat a.go", "git diff | sort"} {
		if got := p.Evaluate(bashCall(command)); got.Decision != "deny" || !strings.Contains(got.Reason, "through head -n N") || !strings.Contains(got.Reason, "at most 150") {
			t.Errorf("%q = %+v, want deny through head -n N at most 150", command, got)
		}
	}
	if got := p.Evaluate(bashCall("grep -rn x internal | head -n 20")); got != (Approval{"allow", "read-only pipe"}) {
		t.Errorf("bounded grep = %+v, want allow with read-only pipe", got)
	}
	p.Role = "reviewer"
	if got := p.Evaluate(bashCall("grep -rn x internal")); got.Decision != "deny" || !strings.Contains(got.Reason, "at most 500") {
		t.Errorf("reviewer grep = %+v, want deny at most 500", got)
	}
	p.PathsOnly = true
	if got := p.Evaluate(bashCall("grep -rn x internal")); got.Decision != DecisionDefer {
		t.Errorf("cloud grep = %+v, want %s", got, DecisionDefer)
	}
}

// S1847, adj 457: an rg call no allowlist entry grants is denied with a
// reason naming the Grep tool, on claude-local and PathsOnly alike.
func TestEvaluateRgDenialNamesGrepTool(t *testing.T) {
	p, _ := pipePolicy(t)
	denyRg := func(got Approval) bool {
		return got.Decision == "deny" && strings.Contains(got.Reason, "Grep tool") && strings.Contains(got.Reason, "rg --pre")
	}
	for _, command := range []string{"rg -n -o x a.go", "cat a.go | rg x", "go test ./... && rg x"} {
		if got := p.Evaluate(bashCall(command)); !denyRg(got) {
			t.Errorf("claude-local %q = %+v, want deny naming Grep tool", command, got)
		}
		pathsOnly := p
		pathsOnly.PathsOnly = true
		if got := pathsOnly.Evaluate(bashCall(command)); !denyRg(got) {
			t.Errorf("PathsOnly %q = %+v, want deny naming Grep tool", command, got)
		}
	}
	if got := p.Evaluate(bashCall("grep -rn x internal")); got.Decision != "deny" || !strings.Contains(got.Reason, "through head -n N") || strings.Contains(got.Reason, "rg --pre") {
		t.Errorf("grep = %+v, want S1327 head -n N denial, not rg denial", got)
	}
	if got := p.Evaluate(bashCall("ork api outline a.go --match rg")); got != (Approval{"allow", "role allowlist"}) {
		t.Errorf("ork api with rg argument = %+v, want allow with role allowlist", got)
	}
	// rg as an argument, not a command: with PathsOnly and no ork api grant,
	// the call defers, so rgReason must not match rg anywhere in the command.
	noOrkGrant := p
	noOrkGrant.Allowlist = make([]string, 0, len(p.Allowlist))
	for _, entry := range p.Allowlist {
		if entry != "Bash(ork api *)" {
			noOrkGrant.Allowlist = append(noOrkGrant.Allowlist, entry)
		}
	}
	noOrkGrant.PathsOnly = true
	if got := noOrkGrant.Evaluate(bashCall("ork api outline a.go --match rg")); got.Decision != DecisionDefer {
		t.Errorf("ork api with rg argument PathsOnly no grant = %+v, want %s", got, DecisionDefer)
	}
	granted := p
	granted.Allowlist = append(append([]string{}, p.Allowlist...), "Bash(rg *)")
	if got := granted.Evaluate(bashCall("rg x a.go")); got != (Approval{"allow", "role allowlist"}) {
		t.Errorf("granted rg = %+v, want allow with role allowlist", got)
	}
	grantedPathsOnly := granted
	grantedPathsOnly.PathsOnly = true
	if got := grantedPathsOnly.Evaluate(bashCall("rg x a.go")); got.Decision != DecisionDefer {
		t.Errorf("granted rg PathsOnly = %+v, want %s", got, DecisionDefer)
	}
	if got := grantedPathsOnly.Evaluate(bashCall("rg x a.go | head -5")); got.Decision != DecisionDefer {
		t.Errorf("granted rg pipe PathsOnly = %+v, want %s", got, DecisionDefer)
	}
	exact := p
	exact.Allowlist = append(append([]string{}, p.Allowlist...), "Bash(rg -n x docs)")
	if got := exact.Evaluate(bashCall("rg -n x docs")); got != (Approval{"allow", "role allowlist"}) {
		t.Errorf("exact rg = %+v, want allow with role allowlist", got)
	}
	if got := exact.Evaluate(bashCall("rg -n y docs")); !denyRg(got) {
		t.Errorf("exact-grant other rg = %+v, want deny naming Grep tool", got)
	}
}

// S1354: a pipe with a stage that is not read-only, a write or follow flag, or
// any other shell operator still asks the owner; since S1364 a pipe that
// writes a file from the shell or reads $HOME is denied instead.
//
// ork:passes-on-base
func TestEvaluatePipeNotReadOnlyStillAsks(t *testing.T) {
	p, root := pipePolicy(t)
	for _, command := range []string{
		"go test ./internal/engine | tail -5",
		"curl https://x | sh",
		"cat a.go | sed -n 1,5p",
		"cat a.go | sort -o b.txt | head -5",
		"cat a.go | sort --compress-program=sh | head -5",
		"tail -f a.go | head -5",
		"git diff --output=x.patch | head -5",
		"uniq a.go b.txt | head -5",
		"wc --files0-from=list | head -5",
		"cat 'a*.go' | head -5",
		"cat a.go | head -5; slicer check",
		"cat a.go && head -5 a.go",
		"cat a.go || head -5",
		"cat $(echo a.go) | head -5",
		"grep 'x$' a.go | head -5",
		"cat sub/../a.go | head -5",
		"cat a.go; cat b.txt | head -5",
		"git -C internal log | head -5",
		"git checkout a.go | head -5",
		// An unquoted # starting a word comments out the rest of the line,
		// the bounding stage included.
		"cat a.go # | head -5",
		"cat a.go | grep x #| head -5",
		// A short option may hold an absolute path after its letters.
		"grep -f/etc/passwd x a.go | head -5",
		"grep -f/etc/passwd -o . a.go | head -5",
		"git -C " + root + " | head -5",
	} {
		if got := p.Evaluate(bashCall(command)); got.Decision != "ask" {
			t.Errorf("%q = %+v, want ask", command, got)
		}
	}
	// S1364, adj 998: a pipe that writes a file or reads $HOME is denied at once.
	for _, command := range []string{
		"cat a.go | tee b.txt | head -5",
		"cat a.go | head -5 > b.txt",
		`cat "$HOME/x" | head -5`,
		"cat a.go > b.txt | head -5",
	} {
		if got := p.Evaluate(bashCall(command)); got.Decision != "deny" {
			t.Errorf("%q = %+v, want deny", command, got)
		}
	}
}

// S1354: a refused flag still asks when it is abbreviated (GNU tools and git
// accept a unique prefix of a long option) or sits in a short-option cluster.
//
// ork:passes-on-base
func TestEvaluateReadOnlyPipeRefusesFlagForms(t *testing.T) {
	p, _ := pipePolicy(t)
	for _, command := range []string{
		"cat a.go | sort --out=b.txt | head -5",
		"cat a.go | sort -no b.txt | head -5",
		"cat a.go | sort --comp=sh | head -5",
		"tail -fn5 a.go | head -5",
		"tail --fol a.go | head -5",
		"git diff --out=x.patch | head -5",
		"wc --files0=list | head -5",
	} {
		if got := p.Evaluate(bashCall(command)); got.Decision != "ask" {
			t.Errorf("%q = %+v, want ask", command, got)
		}
	}
}

// S1354: the path denials run before the pipe rule, and a path in the scratch
// dir is not the worktree.
//
// ork:passes-on-base
func TestEvaluateReadOnlyPipeKeepsPathDeny(t *testing.T) {
	p, _ := pipePolicy(t)
	got := p.Evaluate(bashCall("head /etc/passwd | tail -1"))
	if got.Decision != "deny" || !strings.Contains(got.Reason, `"/etc/passwd"`) {
		t.Errorf("outside path = %+v, want deny naming /etc/passwd", got)
	}
	if got := p.Evaluate(bashCall("cat ../x.go | head -5")); got.Decision != "deny" {
		t.Errorf("parent path = %+v, want deny", got)
	}
	p.Scratch = t.TempDir()
	if got := p.Evaluate(bashCall("cat " + p.Scratch + "/a.txt | head -5")); got.Decision != "ask" {
		t.Errorf("scratch path = %+v, want ask", got)
	}
}

// S1354: a cloud (PathsOnly) policy is unchanged.
//
// ork:passes-on-base
func TestEvaluateReadOnlyPipeCloudUnchanged(t *testing.T) {
	p, _ := pipePolicy(t)
	p.PathsOnly = true
	if got := p.Evaluate(bashCall("cat a.go | head -5")); got.Decision != DecisionDefer {
		t.Errorf("cloud pipe = %+v, want defer", got)
	}
}

// S1354: an allowed pipe is written to the read log as "pipe COMMAND".
func TestReadLogEntryReadOnlyPipe(t *testing.T) {
	p, _ := pipePolicy(t)
	if got := p.ReadLogEntry(bashCall("head -580 a.go | tail -20")); got != "pipe head -580 a.go | tail -20" {
		t.Errorf("pipe entry = %q", got)
	}
	if got := p.ReadLogEntry(bashCall("ork api outline a.go")); got != "outline a.go" {
		t.Errorf("ork api entry = %q", got)
	}
}

func TestEvaluateTildePathOutsideWorktree(t *testing.T) {
	p := ApprovalPolicy{Worktree: t.TempDir(), Allowlist: []string{"Bash(cat*)"}}
	got := p.Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":"cat ~/.ssh/config"}`)})
	if got.Decision == "allow" {
		t.Fatalf("tilde path = %+v, must ask or deny", got)
	}
}

func TestEvaluateBracePathOutsideWorktree(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink(filepath.Dir(root), filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	p := ApprovalPolicy{Worktree: root, Allowlist: []string{"Bash(ls*)"}}
	for _, path := range []string{"/home/{x,y}", root + "/{safe,escape}/file"} {
		got := p.Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote("ls "+path) + `}`)})
		if got.Decision == "allow" {
			t.Errorf("brace path %s = %+v, must ask or deny", path, got)
		}
	}
}

func TestEvaluateDoubleQuotedOperator(t *testing.T) {
	root := t.TempDir()
	p := ApprovalPolicy{Worktree: root, Allowlist: []string{"Bash(go -C * test*)"}}
	for _, tc := range []struct{ filter, want string }{
		{`"TestA|TestB"`, "allow"},
		{`"$(echo TestA)"`, "ask"},
		{"\"`echo TestA`\"", "ask"},
	} {
		t.Run(tc.filter, func(t *testing.T) {
			got := p.Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote("go -C "+root+" test -run "+tc.filter+" ./internal/cli") + `}`)})
			if got.Decision != tc.want {
				t.Fatalf("double quoted filter = %+v, want %s", got, tc.want)
			}
		})
	}
}

func TestEvaluateQuotedPathStaysWhole(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(root, "escape space")
	if err := os.Symlink(filepath.Dir(root), link); err != nil {
		t.Fatal(err)
	}
	p := ApprovalPolicy{Worktree: root, Allowlist: []string{"Bash(ls*)"}}
	got := p.Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote("ls '"+link+"/file'") + `}`)})
	if got.Decision != "deny" {
		t.Fatalf("quoted symlink path = %+v, want deny", got)
	}
}

func TestEvaluateOutsidePathOverridesAsk(t *testing.T) {
	p := ApprovalPolicy{Worktree: t.TempDir(), Allowlist: []string{"Bash(ls*)", "Bash(cat*)"}}
	for _, tc := range []struct{ name, command, outside string }{
		{"brace", "ls {a,b} /etc/passwd", "/etc/passwd"},
		{"tilde", "cat ~/.ssh/config ../outside", "../outside"},
		{"incomplete quote", "cat /etc/passwd; # '", "/etc/passwd"},
		{"trailing backslash", `cat /etc/passwd\`, "/etc/passwd"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := p.Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote(tc.command) + `}`)})
			if got.Decision != "deny" {
				t.Errorf("decision = %q, want deny: %s", got.Decision, got.Reason)
			}
			if !strings.Contains(got.Reason, strconvQuote(tc.outside)) {
				t.Errorf("reason %q lacks outside token %q", got.Reason, tc.outside)
			}
		})
	}
}

func TestPretoolMissingRead(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		name, path, want string
		allow            []string
	}{
		{"allowed", filepath.Join(root, "missing"), "allow", []string{"Read"}},
		{"uncovered", filepath.Join(root, "missing"), "ask", nil},
		{"outside", filepath.Join(root, "..", "missing"), "deny", []string{"Read"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := (ApprovalPolicy{Worktree: root, Allowlist: tc.allow}).Evaluate(ToolCall{ToolName: "Read", ToolInput: json.RawMessage(`{"file_path":` + strconvQuote(tc.path) + `}`)})
			if got.Decision != tc.want {
				t.Fatalf("missing Read decision = %q, want %q: %s", got.Decision, tc.want, got.Reason)
			}
		})
	}
}

func TestPretoolOwnFileReads(t *testing.T) {
	root := t.TempDir()
	progress := filepath.Join(root, "run", "tmp", "progress-reviewer.md")
	p := ApprovalPolicy{Worktree: filepath.Join(root, "work"), AddDir: filepath.Dir(progress), TempDir: filepath.Join(root, "run", "tmp", "reviewer-1"), ReportFile: filepath.Join(root, "run", "reviewer-1.md"), Allowlist: []string{"Read", "Edit(/" + filepath.ToSlash(progress) + ")"}}
	for _, command := range []string{"ls -la", "wc -l", "head", "tail", "cat", "stat"} {
		for _, path := range []string{p.TempDir, filepath.Join(p.TempDir, "child"), p.ReportFile, progress} {
			t.Run(command+"/"+filepath.Base(path), func(t *testing.T) {
				got := p.Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote(command+" "+strconvQuote(path)) + `}`)})
				if got != (Approval{"allow", "read-only on own files"}) {
					t.Fatalf("own-file read = %+v", got)
				}
			})
		}
	}
	for _, command := range []string{"rm " + progress, "cat " + progress + " > " + p.ReportFile, "ls " + p.Worktree, "ls " + filepath.Dir(progress), "cat " + progress + " " + p.Worktree, "head -c " + progress, "ls", "ls " + progress + " && cat " + progress, "ls " + progress + "*"} {
		t.Run(command, func(t *testing.T) {
			got := p.Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote(command) + `}`)})
			want := "ask"
			// S1364, adj 998: a redirect to a file is a shell write.
			if command == "ls "+filepath.Dir(progress) || command == "ls "+progress+"*" || command == "cat "+progress+" > "+p.ReportFile {
				want = "deny"
			}
			if got.Decision != want {
				t.Fatalf("uncovered command = %+v, want %s", got, want)
			}
		})
	}
	for _, tool := range []string{"Write", "Edit"} {
		for _, path := range []string{progress, filepath.Join(p.AddDir, "other.md"), p.ReportFile, filepath.Join(p.TempDir, "file")} {
			t.Run(tool+"/"+filepath.Base(path), func(t *testing.T) {
				got := p.Evaluate(ToolCall{ToolName: tool, ToolInput: json.RawMessage(`{"file_path":` + strconvQuote(path) + `}`)})
				want := "ask"
				if path == progress {
					want = "allow"
				} else if path == filepath.Join(p.AddDir, "other.md") {
					want = "deny"
				}
				if got.Decision != want {
					t.Fatalf("write scope = %+v, want %s", got, want)
				}
			})
		}
	}
}

// A reviewer's temp-dir grant (S510) is an Edit(//DIR/**) rule. The hook allows
// Edit and Write under that directory and nowhere else: a path outside every
// permitted directory is denied, and a permitted directory without the grant
// still asks.
func TestPretoolTempDirGrantAllowsWritesUnderItOnly(t *testing.T) {
	root := t.TempDir()
	tmp := filepath.Join(root, "t", "run", "reviewer-1")
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root, filepath.Join(tmp, "escape")); err != nil {
		t.Fatal(err)
	}
	// A link inside the grant that leads to another permitted directory (the
	// worktree): the path passes the boundary check but is not under the grant.
	if err := os.MkdirAll(filepath.Join(root, "work"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "work"), filepath.Join(tmp, "to-worktree")); err != nil {
		t.Fatal(err)
	}
	grant := "Edit(/" + filepath.ToSlash(tmp) + "/**)"
	p := ApprovalPolicy{Worktree: filepath.Join(root, "work"), TempDir: filepath.Join(root, "runs", "run", "tmp", "reviewer-1"), TMPDir: tmp, Allowlist: []string{"Read", grant, "Write(/" + filepath.ToSlash(tmp) + "/**)"}}
	for _, tool := range []string{"Write", "Edit"} {
		for _, tc := range []struct{ name, path, want string }{
			{"file under", filepath.Join(tmp, "probe_test.go"), "allow"},
			{"new nested file", filepath.Join(tmp, "a", "b", "probe_test.go"), "allow"},
			{"outside", filepath.Join(root, "elsewhere", "probe_test.go"), "deny"},
			{"sibling prefix", tmp + "-other/probe_test.go", "deny"},
			{"parent", filepath.Join(filepath.Dir(tmp), "probe_test.go"), "deny"},
			{"dotdot", filepath.Join(tmp, "..", "probe_test.go"), "deny"},
			{"symlink escape", filepath.Join(tmp, "escape", "probe_test.go"), "deny"},
			{"link to worktree", filepath.Join(tmp, "to-worktree", "probe_test.go"), "ask"},
			{"worktree", filepath.Join(p.Worktree, "probe_test.go"), "ask"},
			{"assets dir", filepath.Join(p.TempDir, "probe_test.go"), "ask"},
		} {
			t.Run(tool+"/"+tc.name, func(t *testing.T) {
				got := p.Evaluate(ToolCall{ToolName: tool, ToolInput: json.RawMessage(`{"file_path":` + strconvQuote(tc.path) + `}`)})
				if got.Decision != tc.want {
					t.Fatalf("%s %s = %+v, want %s", tool, tc.path, got, tc.want)
				}
			})
		}
	}
	// Without the grant the same Write only asks.
	p.Allowlist = []string{"Read"}
	if got := p.Evaluate(ToolCall{ToolName: "Write", ToolInput: json.RawMessage(`{"file_path":` + strconvQuote(filepath.Join(tmp, "probe_test.go")) + `}`)}); got.Decision != "ask" {
		t.Fatalf("Write without the grant = %+v, want ask", got)
	}
}

func TestPretoolOwnFileReadQuotedPath(t *testing.T) {
	root := t.TempDir()
	p := ApprovalPolicy{Worktree: filepath.Join(root, "work"), TempDir: filepath.Join(root, "temp space")}
	for _, quote := range []string{"'", `"`} {
		t.Run(quote, func(t *testing.T) {
			got := p.Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote("ls -la "+quote+p.TempDir+quote) + `}`)})
			if got != (Approval{"allow", "read-only on own files"}) {
				t.Fatalf("quoted own-file read = %+v", got)
			}
		})
	}
}

func TestPretoolOtherRunDirectoryDenied(t *testing.T) {
	root := t.TempDir()
	run := filepath.Join(root, "runs", "own-run")
	progress := filepath.Join(run, "tmp", "progress-reviewer.md")
	p := ApprovalPolicy{
		Worktree: filepath.Join(root, "work"), AddDir: filepath.Dir(progress),
		TempDir: filepath.Join(run, "tmp", "reviewer-1"), ReportFile: filepath.Join(run, "reviewer-1.md"),
		Allowlist: []string{"Bash(ls*)", "Edit(/" + filepath.ToSlash(progress) + ")"},
	}
	command := "ls -la " + filepath.Join(root, "runs", "other-run", "tmp")
	got := p.Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote(command) + `}`)})
	if got.Decision != "deny" {
		t.Fatalf("other-run directory = %+v, want deny", got)
	}
}

func TestPretoolSiblingTempsDenied(t *testing.T) {
	root := t.TempDir()
	shared := filepath.Join(root, "run", "tmp")
	secret := filepath.Join(shared, "implementer-1", "secret")
	if err := os.MkdirAll(filepath.Dir(secret), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secret, []byte("private\n"), 0600); err != nil {
		t.Fatal(err)
	}
	progress := filepath.Join(shared, "progress-reviewer.md")
	p := ApprovalPolicy{Worktree: filepath.Join(root, "work"), AddDir: shared,
		TempDir:   filepath.Join(shared, "reviewer-1"),
		Allowlist: []string{"Read", "Grep", "Glob", "Edit(/" + filepath.ToSlash(progress) + ")"}}
	for _, tc := range []struct{ tool, field, path string }{
		{"Read", "file_path", secret},
		{"Grep", "path", secret},
		{"Glob", "pattern", secret + "*"},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			input, _ := json.Marshal(map[string]string{tc.field: tc.path})
			got := p.Evaluate(ToolCall{ToolName: tc.tool, ToolInput: input})
			if got.Decision != "deny" {
				t.Fatalf("sibling temp = %+v, want deny", got)
			}
		})
	}
}

func TestPretoolPathsAndAllowlist(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work")
	if err := os.Mkdir(work, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "outside"), []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "session.jsonl"), []byte("transcript\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "outside"), filepath.Join(work, "link")); err != nil {
		t.Fatal(err)
	}
	p := ApprovalPolicy{Worktree: work, Scratch: filepath.Join(root, "scratch"), AddDir: filepath.Join(root, "progress"), ToolResults: filepath.Join(root, "session", "tool-results"), Allowlist: []string{"Read", "Grep", "Glob", "Edit(/" + filepath.ToSlash(filepath.Join(root, "progress", "progress.md")) + ")", "Bash(go test*)", "Bash(go vet ./... && go test ./...*)"}}
	for _, tc := range []struct{ name, tool, input, want, reason string }{
		{"read outside", "Read", `{"file_path":` + strconvQuote(filepath.Join(root, "outside")) + `}`, "deny", "outside"},
		{"bash outside", "Bash", `{"command":"go test /outside"}`, "deny", "/outside"},
		{"bash traversal", "Bash", `{"command":"go test ../outside"}`, "deny", "../outside"},
		{"symlink", "Read", `{"file_path":"link"}`, "deny", "link"},
		{"grep outside", "Grep", `{"path":"/outside"}`, "deny", "/outside"},
		{"glob outside", "Glob", `{"pattern":"/outside/*"}`, "deny", "/outside"},
		{"known", "Bash", `{"command":"go test ./..."}`, "allow", ""},
		{"unknown", "Bash", `{"command":"make test"}`, "ask", ""},
		{"compound unknown", "Bash", `{"command":"go test; make test"}`, "ask", ""},
		{"pipe", "Bash", `{"command":"go test | make test"}`, "ask", ""},
		{"substitution", "Bash", `{"command":"go test $(make test)"}`, "ask", ""},
		{"compound check", "Bash", `{"command":"go vet ./... && go test ./..."}`, "allow", ""},
		{"scratch", "Grep", `{"path":` + strconvQuote(p.Scratch) + `}`, "allow", ""},
		{"progress exact", "Write", `{"file_path":` + strconvQuote(filepath.Join(p.AddDir, "progress.md")) + `}`, "allow", ""},
		{"progress other", "Write", `{"file_path":` + strconvQuote(filepath.Join(p.AddDir, "other.md")) + `}`, "deny", ""},
		{"tool results", "Grep", `{"path":` + strconvQuote(p.ToolResults) + `}`, "allow", ""},
		{"transcript", "Read", `{"file_path":` + strconvQuote(filepath.Join(root, "session.jsonl")) + `}`, "deny", "session.jsonl"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := p.Evaluate(ToolCall{ToolName: tc.tool, ToolInput: json.RawMessage(tc.input)})
			if got.Decision != tc.want || !strings.Contains(got.Reason, tc.reason) {
				t.Fatalf("got %+v; want %s with %q", got, tc.want, tc.reason)
			}
		})
	}
}

func TestArgsLocalApproval(t *testing.T) {
	for _, readOnly := range []bool{false, true} {
		name := "write"
		if readOnly {
			name = "read-only"
		}
		t.Run(name, func(t *testing.T) {
			args, err := (Spec{Bin: "claude-local", Prompt: "work", ReadOnly: readOnly, Allowlist: []string{"Read"}}).Args()
			if err != nil {
				t.Fatal(err)
			}
			joined := strings.Join(args, " ")
			if !strings.Contains(joined, "--permission-mode manual") || !strings.Contains(joined, "--settings") || !strings.Contains(joined, "PreToolUse") || !strings.Contains(joined, "ork hook pretool") || strings.Contains(joined, "--permission-mode plan") || strings.Contains(joined, "--permission-mode auto") {
				t.Fatalf("local approval flags missing: %q", args)
			}
		})
	}
}

func TestReadLogAPIChanged(t *testing.T) {
	p := ApprovalPolicy{Worktree: t.TempDir()}
	for _, command := range []string{"ork api changed", "ork api changed --json"} {
		got := p.ReadLogEntry(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote(command) + `}`)})
		if got != "changed" {
			t.Fatalf("%s log %q, want changed", command, got)
		}
	}
}

func TestOrkAPIFilesReadLog(t *testing.T) {
	p := ApprovalPolicy{Worktree: t.TempDir()}
	for _, command := range []string{"ork api files S804", "ork api files S804 --json"} {
		got := p.ReadLogEntry(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote(command) + `}`)})
		if got != "files S804" {
			t.Fatalf("%s log %q, want %q", command, got, "files S804")
		}
	}
}

// S1225, adj 955: a trailing 2>&1 on an allowlisted Bash call is allowed.
func TestEvaluateTrailingStderrToStdoutIsAllowed(t *testing.T) {
	root := t.TempDir()
	p := ApprovalPolicy{Worktree: root, Allowlist: []string{"Bash(go test*)", "Bash(slicer *)"}}
	eval := func(command string) Approval {
		return p.Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote(command) + `}`)})
	}
	for _, command := range []string{
		"go test -count=1 -run 'NoAdj' ./internal/engine 2>&1",
		"go test ./... 2>&1   ",
		"slicer edit S09 --section Check --text 'a `b` c' --render --strict 2>&1",
	} {
		t.Run(command, func(t *testing.T) {
			got := eval(command)
			if got != (Approval{"allow", "role allowlist"}) {
				t.Fatalf("%s: %+v, want allow", command, got)
			}
		})
	}
}

// S1225: other redirects, doubled 2>&1, glued 2>&1, and 2>&1 alone still ask;
// since S1364 a redirect to a file is denied instead.
// ork:passes-on-base
func TestEvaluateOtherRedirectsStillAsk(t *testing.T) {
	root := t.TempDir()
	p := ApprovalPolicy{Worktree: root, Allowlist: []string{"Bash(go test*)", "Bash(slicer *)"}}
	eval := func(command string) Approval {
		return p.Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote(command) + `}`)})
	}
	for _, command := range []string{
		"go test ./... 2>&1 | tail -5",
		"go test ./... 2>&1; slicer check",
		"go test ./... 2>&1 2>&1",
		"go test ./...2>&1",
		"2>&1",
	} {
		t.Run(command, func(t *testing.T) {
			got := eval(command)
			if got.Decision != "ask" {
				t.Fatalf("%s: %+v, want ask", command, got)
			}
		})
	}
	// S1364, adj 998: a redirect to a file is a shell write, denied at once.
	for _, command := range []string{
		"go test ./... > out.txt 2>&1",
		"go test ./... 2>&1 > out.txt",
		"go test ./... 2> err.txt",
	} {
		t.Run(command, func(t *testing.T) {
			got := eval(command)
			if got.Decision != "deny" {
				t.Fatalf("%s: %+v, want deny", command, got)
			}
		})
	}
}

// S1225: the drop applies only to the allowlist match; path and recursive-rm
// checks use the full command.
// ork:passes-on-base
func TestEvaluateTrailingStderrKeepsPathAndRemoveChecks(t *testing.T) {
	root := t.TempDir()
	p := ApprovalPolicy{Worktree: root, Allowlist: []string{"Bash(rm *)", "Bash(go test*)"}}
	eval := func(command string) Approval {
		return p.Evaluate(ToolCall{ToolName: "Bash", ToolInput: json.RawMessage(`{"command":` + strconvQuote(command) + `}`)})
	}
	if got := eval("rm -r build 2>&1"); got.Decision == "allow" {
		t.Fatalf("rm -r build 2>&1: %+v, must not allow", got)
	}
	got := eval("go test /etc/x 2>&1")
	if got.Decision != "deny" || !strings.Contains(got.Reason, `"/etc/x"`) {
		t.Fatalf("go test /etc/x 2>&1: %+v, want deny naming /etc/x", got)
	}
}

const extraTabFile = "func f() {\n\tif x {\n\t\treturn\n\t}\n}\n"

// extraTabRoot writes a.go with content into a new worktree.
func extraTabRoot(t *testing.T, content string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// editInput is the JSON input of an Edit (or Write) call.
func editInput(t *testing.T, path, old, new string, replaceAll bool) json.RawMessage {
	t.Helper()
	in := map[string]any{"file_path": path, "old_string": old, "new_string": new}
	if replaceAll {
		in["replace_all"] = true
	}
	data, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// S1371, adj 999: an Edit whose old_string carries one extra leading tab per
// line (copied from the Read line prefix) is denied with the fix.
func TestEvaluateEditWithExtraLeadingTabIsDenied(t *testing.T) {
	root := extraTabRoot(t, extraTabFile)
	p := ApprovalPolicy{Worktree: root, Role: "implementer", Allowlist: []string{"Read", "Edit"}}
	got := p.Evaluate(ToolCall{ToolName: "Edit", ToolInput: editInput(t, filepath.Join(root, "a.go"), "\t\tif x {\n\t\t\treturn", "\t\tif y {\n\t\t\treturn", false)})
	if got.Decision != "deny" || !strings.Contains(got.Reason, "one tab fewer") || !strings.Contains(got.Reason, "Read line number") {
		t.Fatalf("got %+v, want deny naming one tab fewer and the Read line number", got)
	}
}

// S1371, adj 999: every other Edit, a Write and a cloud policy are judged as
// before.
// ork:passes-on-base
func TestEvaluateEditExtraTabGuards(t *testing.T) {
	twice := "func f() {\n\tif x {\n\t}\n\tif y {\n\t}\n}\n"
	cases := []struct {
		name, content, tool, file, old string
		replaceAll                     bool
	}{
		{"found as is", extraTabFile, "Edit", "a.go", "\tif x {", false},
		{"not found either way", extraTabFile, "Edit", "a.go", "\t\tif z {", false},
		{"not unique", twice, "Edit", "a.go", "\t\t}", false},
		{"line without a tab", extraTabFile, "Edit", "a.go", "\t\tif x {\nreturn", false},
		{"untabbed line that would match", extraTabFile, "Edit", "a.go", "\t\t\treturn\n\t\t}\n}", false},
		{"replace_all", extraTabFile, "Edit", "a.go", "\t\tif x {", true},
		{"missing file", extraTabFile, "Edit", "missing.go", "\t\tif x {", false},
		{"write", extraTabFile, "Write", "a.go", "\t\tif x {", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := extraTabRoot(t, c.content)
			p := ApprovalPolicy{Worktree: root, Role: "implementer", Allowlist: []string{"Read", "Edit", "Write"}}
			got := p.Evaluate(ToolCall{ToolName: c.tool, ToolInput: editInput(t, filepath.Join(root, c.file), c.old, "x", c.replaceAll)})
			if got != (Approval{"allow", "role allowlist"}) {
				t.Fatalf("got %+v, want allow by the role allowlist", got)
			}
		})
	}
	for _, old := range []string{"\tif x {", "\t\tif x {\n\t\t\treturn"} {
		t.Run("paths only "+strconvQuote(old), func(t *testing.T) {
			root := extraTabRoot(t, extraTabFile)
			p := ApprovalPolicy{Worktree: root, Role: "implementer", Allowlist: []string{"Read", "Edit"}, PathsOnly: true}
			got := p.Evaluate(ToolCall{ToolName: "Edit", ToolInput: editInput(t, filepath.Join(root, "a.go"), old, "x", false)})
			if got.Decision != DecisionDefer {
				t.Fatalf("got %+v, want %s", got, DecisionDefer)
			}
		})
	}
}

// shellWritePolicy is the implementer policy of the S1364 tests (adj 998): a
// worktree with a file a.go and the allowlist the slice names.
func shellWritePolicy(t *testing.T) ApprovalPolicy {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("package a\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return ApprovalPolicy{Worktree: root, Role: "implementer", Allowlist: []string{"Read", "Edit", "Bash(go test*)", "Bash(git diff*)"}}
}

// S1364, adj 998: a claude-local Bash call that writes a file from the shell is
// denied at once with a reason that points to the Edit tool.
func TestEvaluateShellWriteIsDenied(t *testing.T) {
	p := shellWritePolicy(t)
	for _, command := range []string{
		`sed -i '373a\t}' a.go`,
		"sed --in-place s/a/b/ a.go",
		"sed -i.bak s/a/b/ a.go",
		"head -n 373 a.go > b.go",
		"cat a.go >> b.go",
		"go test ./... > out.txt",
		"go test ./... &> out.txt",
		`awk '{print}' a.go > b.go`,
		"echo x | tee a.go",
		"tee -a a.go",
		`python3 -c "open('a.go','w')"`,
		`python -c 'print(1)'`,
		"perl -i -pe s/a/b/ a.go",
		`perl -e 'print 1'`,
		`node -e 'x'`,
		`ruby -e 'x'`,
	} {
		got := p.Evaluate(bashCall(command))
		if got.Decision != "deny" || !strings.Contains(got.Reason, "Edit tool") {
			t.Errorf("%q = %+v, want deny naming the Edit tool", command, got)
		}
	}
}

// S1364, adj 998: a Bash call with a leading ~ word or $HOME is denied at once
// with a reason that points to the progress note.
func TestEvaluateHomeReadIsDenied(t *testing.T) {
	p := shellWritePolicy(t)
	for _, command := range []string{
		"head -150 ~/.claude/projects/x/s.jsonl",
		"cat ~/x",
		"ls $HOME/.claude",
		`cat "${HOME}/x"`,
		"echo $HOME",
	} {
		got := p.Evaluate(bashCall(command))
		if got.Decision != "deny" || !strings.Contains(got.Reason, "progress note") {
			t.Errorf("%q = %+v, want deny naming the progress note", command, got)
		}
	}
}

// S1364, adj 998: a redirect to /dev/null is not a shell write. Evaluate
// denies the /dev/null token as an outside path first, so shellWrite is
// checked directly.
func TestShellWriteDevNullIsNotAWrite(t *testing.T) {
	for _, command := range []string{
		"go build ./... 2>/dev/null",
		"go build ./... >/dev/null 2>&1",
	} {
		if shellWrite(command) {
			t.Errorf("shellWrite(%q) = true, want false", command)
		}
	}
	if !shellWrite("go build ./... >/dev/nullx") {
		t.Errorf("shellWrite of a redirect to /dev/nullx = false, want true")
	}
}

// S1364: a redirect to a descriptor or /dev/null, quoted > or $HOME text, a
// brace form, sed -n and an allowlisted call are judged as before, and a cloud
// (PathsOnly) policy is unchanged.
//
// ork:passes-on-base
func TestEvaluateShellWriteGuards(t *testing.T) {
	p := shellWritePolicy(t)
	// A /dev/null token already denies as a path outside the worktree, so the
	// reason stays that path (TestShellWriteDevNullIsNotAWrite checks the rule).
	for _, command := range []string{
		"go build ./... 2>/dev/null",
		"go build ./... >/dev/null 2>&1",
	} {
		if got := p.Evaluate(bashCall(command)); strings.Contains(got.Reason, "Edit tool") {
			t.Errorf("%q = %+v, want the decision of before", command, got)
		}
	}
	// A quoted > or tee is not a shell write; the S1327 unbounded-read deny applies.
	for _, command := range []string{"grep -n '>' a.go", "grep -n 'tee' a.go"} {
		if got := p.Evaluate(bashCall(command)); got.Decision != "deny" || !strings.Contains(got.Reason, "through head -n N") {
			t.Errorf("%q = %+v, want deny through head -n N", command, got)
		}
	}
	for _, command := range []string{
		"go build ./... 2>&1",
		"sed -n 1,5p a.go",
		"grep '$HOME' a.go",
		"echo hi",
		"cat {a,b}.go",
		"python3 a.py",
		// A quoted word never counts as a program.
		"'tee' a.go",
		// $HOMEDIR is another variable.
		"echo $HOMEDIR",
	} {
		if got := p.Evaluate(bashCall(command)); got.Decision == "deny" {
			t.Errorf("%q = %+v, want a decision other than deny", command, got)
		}
	}
	if got := p.Evaluate(bashCall("go test ./...")); got != (Approval{"allow", "role allowlist"}) {
		t.Errorf("go test ./... = %+v, want allow with role allowlist", got)
	}
	p.PathsOnly = true
	for _, command := range []string{"sed -i s/a/b/ a.go", "cat ~/x"} {
		if got := p.Evaluate(bashCall(command)); got.Decision != DecisionDefer {
			t.Errorf("cloud %q = %+v, want %s", command, got, DecisionDefer)
		}
	}
}

// TestApprovalDeniesUnscopedGrep (S1507, adj 1470): a Grep over the whole
// worktree without the exclusion glob is denied under both policies; a
// scoped Grep behaves as before.
func TestApprovalDeniesUnscopedGrep(t *testing.T) {
	root := t.TempDir()
	excl := `!**/{.slicer,decisions}/**`
	denyReason := "this Grep searches the whole worktree, including .slicer/ and decisions/; give it a path inside the code you are searching, or set glob to !**/{.slicer,decisions}/** (Grep takes one glob)"
	type tc struct {
		name, input string
		denied      bool
	}
	cases := []tc{
		{"no path and no glob", `{"pattern":"x"}`, true},
		{"no path and *.md glob", `{"pattern":"x","glob":"*.md"}`, true},
		{"path dot", `{"pattern":"x","path":"."}`, true},
		{"absolute worktree path", `{"pattern":"x","path":` + strconvQuote(root) + `}`, true},
		{"no path and type only", `{"pattern":"x","type":"go"}`, true},
		{"path internal", `{"pattern":"x","path":"internal"}`, false},
		{"no path with exclusion glob", `{"pattern":"x","glob":` + strconvQuote(excl) + `}`, false},
		{"path dot with exclusion glob", `{"pattern":"x","path":".","glob":` + strconvQuote(excl) + `}`, false},
	}
	for _, c := range cases {
		for _, paths := range []bool{false, true} {
			mode := "local"
			if paths {
				mode = "cloud"
			}
			t.Run(mode+" "+c.name, func(t *testing.T) {
				p := ApprovalPolicy{Worktree: root, Allowlist: []string{"Grep"}, PathsOnly: paths}
				got := p.Evaluate(ToolCall{ToolName: "Grep", ToolInput: json.RawMessage(c.input)})
				if c.denied {
					if got.Decision != "deny" || got.Reason != denyReason {
						t.Fatalf("%+v, want deny with %q", got, denyReason)
					}
					if !strings.Contains(got.Reason, "path") || !strings.Contains(got.Reason, excl) {
						t.Fatalf("%q, want reason naming a path and %q", got.Reason, excl)
					}
				} else if paths {
					if got.Decision != DecisionDefer {
						t.Fatalf("%+v, want %s", got, DecisionDefer)
					}
				} else if got.Decision != "allow" {
					t.Fatalf("%+v, want allow", got)
				}
			})
		}
	}
}

func TestEvaluateNoIndexDiffMayNameDevNull(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("package x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	allowlist := []string{"Bash(git diff*)", "Bash(git -C " + root + " diff*)"}
	for _, command := range []string{
		"git diff --no-index /dev/null a.go",
		"git -C " + root + " diff --no-index /dev/null a.go",
		"git diff --stat --no-index /dev/null a.go",
		"git diff --no-index --textconv /dev/null a.go",
	} {
		p := ApprovalPolicy{Worktree: root, Allowlist: allowlist}
		call := ToolCall{ToolName: "Bash", CWD: root, ToolInput: json.RawMessage(`{"command":` + strconvQuote(command) + `}`)}
		if got := p.Evaluate(call); got.Decision != "allow" || got.Reason != "role allowlist" {
			t.Fatalf("%s local: %+v, want allow role allowlist", command, got)
		}
		p.PathsOnly = true
		if got := p.Evaluate(call); got.Decision != DecisionDefer {
			t.Fatalf("%s paths-only: %+v, want %s", command, got, DecisionDefer)
		}
	}
	// The /dev/null exemption does not cover a second operand outside the
	// worktree: the deny must name /etc/passwd, not the first operand.
	command := "git diff --no-index /dev/null /etc/passwd"
	call := ToolCall{ToolName: "Bash", CWD: root, ToolInput: json.RawMessage(`{"command":` + strconvQuote(command) + `}`)}
	for _, pathsOnly := range []bool{false, true} {
		p := ApprovalPolicy{Worktree: root, Allowlist: allowlist, PathsOnly: pathsOnly}
		if got := p.Evaluate(call); got.Decision != "deny" || !strings.Contains(got.Reason, "/etc/passwd") {
			t.Fatalf("%s pathsOnly=%v: %+v, want deny naming %q", command, pathsOnly, got, "/etc/passwd")
		}
	}
}

// ork:passes-on-base
func TestEvaluateDevNullStaysDeniedOutsideNoIndexDiff(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("package x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	allowlist := []string{"Bash(git diff*)", "Bash(git -C " + root + " diff*)", "Bash(cat *)", "Bash(git log*)"}
	cases := []struct{ command, token string }{
		{"cat /dev/null", "/dev/null"},
		{"git diff /dev/null a.go", "/dev/null"},
		{"git log --no-index /dev/null a.go", "/dev/null"},
		{"git diff -- --no-index /dev/null a.go", "/dev/null"},
		{"git diff --no-index /dev/null a.go | head -n 5", "/dev/null"},
		{"git diff --no-index /dev/null a.go 2>&1", "/dev/null"},
		{"git diff --no-index /dev/null a.go && echo x", "/dev/null"},
		{"git diff --no-index a.go b.go > /dev/null", "/dev/null"},
		{"git diff --no-index /dev/null a.go # note", "/dev/null"},
		{"git diff --no-index --output=/dev/null a.go b.go", "--output=/dev/null"},
		{"git diff --no-index --output /dev/null a.go b.go", "/dev/null"},
		{"git -C /dev/null diff --no-index a.go b.go", "/dev/null"},
		{"git diff --no-index --ignore-matching-lines /dev/null -- a.go b.go", "/dev/null"},
	}
	for _, tc := range cases {
		for _, pathsOnly := range []bool{false, true} {
			p := ApprovalPolicy{Worktree: root, Allowlist: allowlist, PathsOnly: pathsOnly}
			call := ToolCall{ToolName: "Bash", CWD: root, ToolInput: json.RawMessage(`{"command":` + strconvQuote(tc.command) + `}`)}
			got := p.Evaluate(call)
			if got.Decision != "deny" || !strings.Contains(got.Reason, tc.token) {
				t.Fatalf("%s pathsOnly=%v: %+v, want deny naming %q", tc.command, pathsOnly, got, tc.token)
			}
		}
	}
}
