// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/runrec"
)

const citedSource = "def ids():\n    return 1\n"

const citedIntro = "ork copied these files the slice cites into your temp directory before this round (adj 1079). Read the copy, not the original; the copy is read-only. Line anchors in the slice apply to the copy."

// citedSlice makes sib/ids.py, sib/more.py and docs/x.md, and an empty dir
// empty, beside the harness project, and answers `slicer show` with a slice that cites words in
// backticks. It puts the dir that holds the project in *beside.
func citedSlice(t *testing.T, beside *string, words ...string) func(*harnessOpts) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	return func(o *harnessOpts) {
		o.serial = true
		o.routesFor = func(P, W string) []clitest.Route {
			*beside = filepath.Dir(P)
			for _, name := range []string{"sib/ids.py", "sib/more.py", "docs/x.md"} {
				path := filepath.Join(*beside, name)
				citedMkdir(t, filepath.Dir(path))
				if err := os.WriteFile(path, []byte(citedSource), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			citedMkdir(t, filepath.Join(*beside, "empty"))
			raw := pathsSliceJSON(t, [2]string{"Why", spans(words...)})
			return []clitest.Route{
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", P}, Stdout: raw},
				{Tool: "slicer", Args: []string{"show", item, "--json", "--lean", "--root", W}, Stdout: raw},
			}
		}
	}
}

// copyPath is where a role with this process temp dir finds the copy of orig.
func copyPath(tmpDir, orig string) string {
	return tmpDir + "/cited/" + strings.TrimPrefix(orig, "/")
}

// citedCopiesSection is the body of the brief's Cited reference copies section.
func citedCopiesSection(brief string) (string, bool) {
	_, rest, found := strings.Cut(brief, "\n## Cited reference copies\n\n")
	body, _, _ := strings.Cut(rest, "\n## ")
	return strings.TrimRight(body, "\n"), found
}

// requireCopy checks that the request's temp dir holds a read-only copy of orig
// with the want bytes.
func requireCopy(t *testing.T, req Request, orig, want string) {
	t.Helper()
	path := copyPath(req.TMPDir, orig)
	got, err := os.ReadFile(path)
	if err != nil {
		t.Errorf("%s: no copy of %s: %v", req.Role, orig, err)
		return
	}
	if string(got) != want {
		t.Errorf("%s: copy holds %q, want %q", req.Role, got, want)
	}
	if info, err := os.Lstat(path); err != nil || info.Mode() != 0o444 {
		t.Errorf("%s: copy mode %v (%v), want a regular 0444 file", req.Role, info.Mode(), err)
	}
}

func TestCitedFileIsCopiedIntoRoleTempDir(t *testing.T) {
	var beside string
	h := newHarness(t, citedSlice(t, &beside, "../sib/ids.py:1-2"))
	orig := filepath.Join(beside, "sib", "ids.py")
	ran := false
	h.runner.script = func(req Request, _ int) (Result, error) {
		if req.Role == RoleImplementer {
			ran = true
			requireCopy(t, req, orig, citedSource)
			if info, err := os.Stat(filepath.Dir(copyPath(req.TMPDir, orig))); err != nil || info.Mode().Perm() != 0o700 {
				t.Errorf("copy parent dir: %v (%v), want mode 0700", info, err)
			}
		}
		return Result{}, nil
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	if !ran {
		t.Fatal("no implementer ran")
	}
	got, err := os.ReadFile(orig)
	if err != nil || string(got) != citedSource {
		t.Errorf("original changed: %q (%v)", got, err)
	}
	if info, err := os.Stat(orig); err != nil || info.Mode() != 0o600 {
		t.Errorf("original mode %v (%v), want 0600", info.Mode(), err)
	}
}

func TestCitedCopyIsNamedInBrief(t *testing.T) {
	var beside string
	h := newHarness(t, citedSlice(t, &beside, "../sib/more.py", "../sib/ids.py:1-2"))
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	req := h.runner.requests()[0]
	ids, more := filepath.Join(beside, "sib", "ids.py"), filepath.Join(beside, "sib", "more.py")
	want := citedIntro + "\n\n- " + ids + ": " + copyPath(req.TMPDir, ids) + "\n- " + more + ": " + copyPath(req.TMPDir, more)
	if got, found := citedCopiesSection(req.Brief); !found || got != want {
		t.Errorf("Cited reference copies section (found %v):\n%q\nwant:\n%q", found, got, want)
	}
}

// Every vendor gets the copy; none gets a grant it did not have before.
func TestCitedCopyGoesToEveryVendor(t *testing.T) {
	for _, vendor := range []string{"codex", "grok", "codex-local", "claude", "claude-local"} {
		t.Run(vendor, func(t *testing.T) {
			var beside string
			h := newHarness(t, citedSlice(t, &beside, "../sib/ids.py"))
			h.cfg.Lineup[RoleImplementer][0].Vendor = vendor
			orig := filepath.Join(beside, "sib", "ids.py")
			ran := false
			h.runner.script = func(req Request, _ int) (Result, error) {
				if req.Role != RoleImplementer {
					return Result{}, nil
				}
				ran = true
				requireCopy(t, req, orig, citedSource)
				want := citedIntro + "\n\n- " + orig + ": " + copyPath(req.TMPDir, orig)
				if got, _ := citedCopiesSection(req.Brief); got != want {
					t.Errorf("section %q, want %q", got, want)
				}
				var cited []string
				if claudeVendor(vendor) {
					cited = []string{orig} // the adj 1029 grant, unchanged
				}
				if !reflect.DeepEqual(req.CitedPaths, cited) {
					t.Errorf("CitedPaths %q, want %q", req.CitedPaths, cited)
				}
				for _, entry := range req.Allowlist {
					if strings.Contains(entry, "/cited/") || strings.Contains(entry, orig) {
						t.Errorf("allowlist gained %q", entry)
					}
				}
				return Result{}, nil
			}
			h.start()
			if !ran {
				t.Fatal("no implementer ran")
			}
		})
	}
}

// A cited dir is copied file by file, and the brief names it on one line (S1423, adj 1402).
func TestCitedDirIsCopied(t *testing.T) {
	var beside string
	h := newHarness(t, citedSlice(t, &beside, "../docs", "../sib/ids.py"))
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	req := h.runner.requests()[0]
	dir, orig := filepath.Join(beside, "docs"), filepath.Join(beside, "sib", "ids.py")
	want := citedIntro + "\n\n- " + dir + ": " + copyPath(req.TMPDir, dir) + "\n- " + orig + ": " + copyPath(req.TMPDir, orig)
	if got, _ := citedCopiesSection(req.Brief); got != want {
		t.Errorf("section %q, want %q", got, want)
	}
	requireCopy(t, req, filepath.Join(dir, "x.md"), citedSource)
}

// A later attempt of the round reuses the temp dir and replaces the 0444 copy.
func TestCitedCopyIsFreshEachAttempt(t *testing.T) {
	var beside string
	h := newHarness(t, citedSlice(t, &beside, "../sib/ids.py"))
	e := h.start()
	requireState(t, e, runrec.StateAwaitingApproval)
	first := h.runner.requests()[0]
	orig := filepath.Join(beside, "sib", "ids.py")
	requireCopy(t, first, orig, citedSource)
	const changed = "def ids():\n    return 2\n"
	if err := os.WriteFile(orig, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	ran := false
	h.runner.script = func(req Request, _ int) (Result, error) {
		ran = true
		if req.TMPDir != first.TMPDir {
			t.Errorf("attempt 2 temp dir %q, want attempt 1's %q", req.TMPDir, first.TMPDir)
		}
		requireCopy(t, req, orig, changed)
		return Result{}, nil
	}
	if _, err := e.runRound(context.Background(), round{role: RoleImplementer, n: 1, state: runrec.StateImplement}, nil); err != nil {
		t.Fatal(err)
	}
	if !ran {
		t.Fatalf("attempt 2 did not run: %+v", e.Snapshot().Pending)
	}
}

func TestCitedCopyEveryRoundRole(t *testing.T) {
	var beside string
	h := architectHarness(t, citedSlice(t, &beside, "../sib/ids.py"))
	orig := filepath.Join(beside, "sib", "ids.py")
	next := h.runner.script
	dirs := map[string]string{}
	h.runner.script = func(req Request, n int) (Result, error) {
		dirs[req.Role] = req.TMPDir
		requireCopy(t, req, orig, citedSource)
		want := citedIntro + "\n\n- " + orig + ": " + copyPath(req.TMPDir, orig)
		if got, _ := citedCopiesSection(req.Brief); got != want {
			t.Errorf("%s section %q, want %q", req.Role, got, want)
		}
		return next(req, n)
	}
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	seen := map[string]bool{}
	for _, role := range []string{RoleImplementer, RoleReviewer, RoleArchitect, RoleGate} {
		if dirs[role] == "" || seen[dirs[role]] {
			t.Errorf("%s temp dir %q is missing or shared: %v", role, dirs[role], h.runner.roles())
		}
		seen[dirs[role]] = true
	}
}

// ork:passes-on-base
func TestNoCitedFileNoSection(t *testing.T) {
	var beside string
	// A cited dir is granted but holds no regular file.
	h := newHarness(t, citedSlice(t, &beside, "../empty"))
	requireState(t, h.start(), runrec.StateAwaitingApproval)
	for _, req := range h.runner.requests() {
		if _, found := citedCopiesSection(req.Brief); found {
			t.Errorf("%s brief has a Cited reference copies section", req.Role)
		}
		if _, err := os.Lstat(filepath.Join(req.TMPDir, "cited")); !os.IsNotExist(err) {
			t.Errorf("%s temp dir has a cited dir: %v", req.Role, err)
		}
	}
}

// The regular files under a cited dir are copied, at any depth. A link inside
// it is never followed, and a dir with no regular file gives no copy. A file or
// dir cited inside a cited dir is copied again to the same place.
func TestStageCitedCopiesCopiesDirFiles(t *testing.T) {
	dir, tmpDir := t.TempDir(), t.TempDir()
	write := func(path, body string) {
		t.Helper()
		citedMkdir(t, filepath.Dir(path))
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	d := filepath.Join(dir, "d")
	write(filepath.Join(d, "a.md"), "a\n")
	write(filepath.Join(d, "sub", "b.md"), "b\n")
	citedMkdir(t, filepath.Join(d, "e"))
	outside, outsideDir := filepath.Join(dir, "outside.md"), filepath.Join(dir, "outdir")
	write(outside, "keep\n")
	write(filepath.Join(outsideDir, "victim.md"), "keep\n")
	if err := os.Symlink(outside, filepath.Join(d, "l.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideDir, filepath.Join(d, "ls")); err != nil {
		t.Fatal(err)
	}
	dl, empty := filepath.Join(dir, "dl"), filepath.Join(dir, "empty")
	if err := os.Symlink(d, dl); err != nil {
		t.Fatal(err)
	}
	citedMkdir(t, empty)
	// A file and a subdir of d are cited too: each is copied again to the same place.
	a, sub := filepath.Join(d, "a.md"), filepath.Join(d, "sub")
	got, err := stageCitedCopies(tmpDir, []string{empty, dl, d, a, sub})
	if err != nil {
		t.Fatal(err)
	}
	want := []citedCopy{{d, copyPath(tmpDir, d)}, {a, copyPath(tmpDir, a)}, {sub, copyPath(tmpDir, sub)}, {dl, copyPath(tmpDir, dl)}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("copies %q, want %q", got, want)
	}
	for _, c := range []string{d, dl} {
		req := Request{TMPDir: tmpDir}
		requireCopy(t, req, filepath.Join(c, "a.md"), "a\n")
		requireCopy(t, req, filepath.Join(c, "sub", "b.md"), "b\n")
		for _, rel := range []string{"l.md", filepath.Join("ls", "victim.md")} {
			if _, err := os.Lstat(copyPath(tmpDir, filepath.Join(c, rel))); !os.IsNotExist(err) {
				t.Errorf("%s: a link inside the cited dir was followed: %v", filepath.Join(c, rel), err)
			}
		}
	}
}

// A linked file is copied as a plain file with the target's bytes, a linked or
// plain dir with no regular file gives no copy, and the copies come back sorted
// by original.
func TestStageCitedCopiesResolvesAndSorts(t *testing.T) {
	dir, tmpDir := t.TempDir(), t.TempDir()
	file := citedFile(t, filepath.Join(dir, "b.md"))
	sub := citedMkdir(t, filepath.Join(dir, "c"))
	link, linkDir := filepath.Join(dir, "a.md"), filepath.Join(dir, "d")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(sub, linkDir); err != nil {
		t.Fatal(err)
	}
	got, err := stageCitedCopies(tmpDir, []string{sub, file, linkDir, link})
	if err != nil {
		t.Fatal(err)
	}
	want := []citedCopy{{link, copyPath(tmpDir, link)}, {file, copyPath(tmpDir, file)}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("copies %q, want %q", got, want)
	}
	for _, c := range want {
		requireCopy(t, Request{TMPDir: tmpDir}, c.Original, "x\n")
	}
}

// The role may write its temp dir, so a link it leaves where a copy goes must
// not lead ork, outside the sandbox, to write or remove anything else.
func TestStageCitedCopiesDoesNotFollowRoleLinks(t *testing.T) {
	dir := t.TempDir()
	orig := citedFile(t, filepath.Join(dir, "a.md"))
	for _, name := range []string{"the cited dir", "a parent dir", "the copy"} {
		t.Run(name, func(t *testing.T) {
			tmpDir, outside := t.TempDir(), t.TempDir()
			dest := copyPath(tmpDir, orig)
			var link, victim, target string
			switch name {
			case "the cited dir":
				link, target = filepath.Join(tmpDir, "cited"), outside
				victim = filepath.Join(outside, strings.TrimPrefix(orig, "/"))
			case "a parent dir":
				link, target = filepath.Dir(dest), outside
				victim = filepath.Join(outside, "a.md")
			default:
				victim = filepath.Join(outside, "victim")
				link, target = dest, victim
			}
			citedMkdir(t, filepath.Dir(victim))
			if err := os.WriteFile(victim, []byte("keep\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			citedMkdir(t, filepath.Dir(link))
			if err := os.Symlink(target, link); err != nil {
				t.Fatal(err)
			}
			if _, err := stageCitedCopies(tmpDir, []string{orig}); err != nil {
				t.Fatal(err)
			}
			if got, err := os.ReadFile(victim); err != nil || string(got) != "keep\n" {
				t.Errorf("the file behind the link: %q (%v), want it untouched", got, err)
			}
			requireCopy(t, Request{TMPDir: tmpDir}, orig, "x\n")
		})
	}
}

// The section sits after Reference copies, and only when there is a copy.
func TestCitedCopiesFollowReferenceCopies(t *testing.T) {
	in := baseBrief()
	in.Role = RoleImplementer
	in.RefsDir, in.RefFiles = testRefsDir, []string{"python-ref/ids.py"}
	got, err := BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	if _, found := citedCopiesSection(got); found {
		t.Error("a brief with no copy has a Cited reference copies section")
	}
	in.CitedCopies = []citedCopy{{"/srv/a.md", "/tmp/r/cited/srv/a.md"}}
	got, err = BuildBrief(in)
	if err != nil {
		t.Fatal(err)
	}
	want := "- " + filepath.Join(testRefsDir, "python-ref", "ids.py") + "\n\n## Cited reference copies\n\n" + citedIntro + "\n\n- /srv/a.md: /tmp/r/cited/srv/a.md\n\n"
	if !strings.Contains(got, want) {
		t.Errorf("brief lacks %q", want)
	}
}

// A cited file that cannot be read pauses the round before the role starts.
func TestCitedCopyErrorPausesTheRound(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a 0000 file")
	}
	var beside string
	h := newHarness(t, citedSlice(t, &beside, "../sib/ids.py"))
	orig := filepath.Join(beside, "sib", "ids.py")
	if err := os.Chmod(orig, 0); err != nil {
		t.Fatal(err)
	}
	rec := requireState(t, h.start(), runrec.StatePaused)
	if !strings.Contains(rec.Reason, "cited copies: ") || !strings.Contains(rec.Reason, orig) {
		t.Errorf("pause reason %q does not name the cited copy of %s", rec.Reason, orig)
	}
	if got := h.runner.roles(); len(got) != 0 {
		t.Errorf("roles started: %v", got)
	}
}
