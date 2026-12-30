// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

// publishFakeScript is a slicer stand-in for the publish tests. Its state lives
// under --root, so a commit holds each write: items/ID is an item's JSON, keys/KEY
// holds the id a key names (so the key has its spec), specs/ID is the Why
// outline, and notes/ID the notes. The @LOG@ file lists each call. The hook
// at @HOOK@, when present, runs once on the first add, before the add writes.
const publishFakeScript = `#!/bin/sh
root=""
prev=""
for a in "$@"; do
	if [ "$prev" = "--root" ]; then root="$a"; fi
	prev="$a"
done
cmd="$1"
shift
echo "$cmd $*" >> "@LOG@"
mkdir -p "$root/items" "$root/keys" "$root/specs" "$root/notes" "$root/sets"
case "$cmd" in
show)
	printf '%s' '{"id":"S12","notes":["first","second\nnext"]}'
	;;
list)
	printf '['
	first=1
	for f in "$root"/items/*; do
		[ -f "$f" ] || continue
		if [ $first = 0 ]; then printf ','; fi
		first=0
		cat "$f"
	done
	printf ']\n'
	;;
add)
	title="$1"
	shift
	key=""
	while [ $# -gt 0 ]; do
		if [ "$1" = "--key" ]; then key="$2"; fi
		shift
	done
	if [ -f "@HOOK@" ]; then mv "@HOOK@" "@HOOK@.ran"; sh "@HOOK@.ran"; fi
	if [ -f "$root/keys/$key" ]; then
		printf '{"id":"%s","existing":true,"has_slice":true}\n' "$(cat "$root/keys/$key")"
		exit 0
	fi
	n=$(cat "$root/next" 2>/dev/null || echo 1)
	echo $((n + 1)) > "$root/next"
	id="S$n"
	printf '{"id":"%s","title":"%s","status":"open","fields":{"key":"%s"}}\n' "$id" "$title" "$key" > "$root/items/$id"
	echo "$id" > "$root/keys/$key"
	printf '{"id":"%s","existing":false,"has_slice":false}\n' "$id"
	;;
promote)
	id="$1"
	shift
	if [ -f "@PROMOTE_FAIL@" ] && [ "$(cat "@PROMOTE_FAIL@")" = "$id" ]; then
		echo "promote failed for $id" >&2
		exit 1
	fi
	file=""
	while [ $# -gt 0 ]; do
		if [ "$1" = "--file" ]; then file="$2"; fi
		shift
	done
	cp "$file" "$root/specs/$id.md"
	echo '{}'
	;;
set)
	id="$1"
	shift
	printf '%s\n' "$@" > "$root/sets/$id"
	echo '{}'
	;;
note)
	id="$1"
	shift
	for a in "$@"; do
		case "$a" in --text=*) printf '%s\n' "${a#--text=}" >> "$root/notes/$id" ;; esac
	done
	echo '{}'
	;;
*)
	echo "unknown $cmd" >&2
	exit 2
	;;
esac
`

const publishKey = "tool-feedback-ork-aaaaaaaa"

// publishEnv is a bare origin, the project checkout A on main tracking it, and
// the fake slicer, with the state directory the publish works in.
type publishEnv struct {
	t      *testing.T
	root   string
	origin string
	A      string
	state  string
	log    string
	hook   string
	fake   string
	deps   Deps
}

func newPublishEnv(t *testing.T) *publishEnv {
	t.Helper()
	parallel(t)
	root := t.TempDir()
	e := &publishEnv{t: t, root: root, origin: filepath.Join(root, "origin.git"), A: filepath.Join(root, "a"),
		state: filepath.Join(root, "state"), log: filepath.Join(root, "slicer.log"), hook: filepath.Join(root, "hook.sh"),
		fake: filepath.Join(root, "bin", "slicer")}
	script := strings.NewReplacer("@LOG@", e.log, "@HOOK@", e.hook, "@PROMOTE_FAIL@", filepath.Join(root, "promote-fail")).Replace(publishFakeScript)
	writeFile(t, e.fake, script)
	if err := os.Chmod(e.fake, 0o755); err != nil {
		t.Fatal(err)
	}
	gitRun(t, root, "init", "-q", "--bare", "-b", "main", e.origin)
	gitRun(t, root, "init", "-q", "-b", "main", e.A)
	gitRun(t, e.A, "remote", "add", "origin", e.origin)
	writeFile(t, filepath.Join(e.A, "one.txt"), "one\n")
	gitRun(t, e.A, "add", "-A")
	gitRun(t, e.A, "commit", "-q", "-m", "init")
	gitRun(t, e.A, "push", "-q", "-u", "origin", "main")
	e.deps = Deps{Slicer: slicercli.Client{Bin: e.fake}, Now: func() time.Time { return time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC) }}
	return e
}

func (e *publishEnv) project() registry.Project {
	return registry.Project{Name: "ork", Path: e.A}
}

// pushFromA commits a file in A and pushes it, so origin holds the fake's state.
func (e *publishEnv) pushFromA(files map[string]string) {
	e.t.Helper()
	for name, text := range files {
		writeFile(e.t, filepath.Join(e.A, name), text)
	}
	gitRun(e.t, e.A, "add", "-A")
	gitRun(e.t, e.A, "commit", "-q", "-m", "state")
	gitRun(e.t, e.A, "push", "-q", "origin", "main")
}

func publishReq(key, title string) PublishRequest {
	return PublishRequest{Key: key, Tool: "ork", Title: title, Why: "## " + title + "\n\n### Why\n\nseen\n", Repeat: "repeat tool feedback (friction) from reviewer"}
}

func TestPublishFeedbackCommitsAndPushes(t *testing.T) {
	e := newPublishEnv(t)
	before := gitRun(t, e.origin, "rev-parse", "main")
	res, err := PublishFeedback(context.Background(), e.deps, e.project(), e.state, publishReq(publishKey, "Do the thing"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != PublishFiled || !res.Committed || res.ID != "S1" {
		t.Fatalf("result = %+v, want S1 filed and committed", res)
	}
	after := gitRun(t, e.origin, "rev-parse", "main")
	if n := gitRun(t, e.origin, "rev-list", "--count", before+".."+after); n != "1" {
		t.Errorf("origin gained %s commits, want 1", n)
	}
	if files := gitRun(t, e.origin, "show", "--name-only", "--format=", after); !strings.Contains(files, "items/S1") {
		t.Errorf("the commit holds %q, want the slice write items/S1", files)
	}
	if got := gitRun(t, e.A, "rev-parse", "main"); got != after {
		t.Errorf("main checkout = %s, want the pushed %s", got, after)
	}
	if msg := gitRun(t, e.origin, "log", "-1", "--format=%B", after); msg != "Tool feedback: S1 Do the thing" {
		t.Errorf("commit message = %q, want the subject alone", msg)
	}
	if _, err := os.Stat(filepath.Join(publishDir(e.state, e.A), "worktree")); !os.IsNotExist(err) {
		t.Errorf("the temporary worktree is left: %v", err)
	}
	if list := gitRun(t, e.A, "worktree", "list"); strings.Count(list, "\n") != 0 {
		t.Errorf("worktrees = %q, want only the checkout", list)
	}
}

// A project in a folder of its repository writes its slicer state under that
// folder, in the temporary worktree and so in the commit (S2098, *proposed*).
func TestPublishFeedbackWritesUnderTheProjectFolder(t *testing.T) {
	e := newPublishEnv(t)
	e.pushFromA(map[string]string{"sub/keep.txt": "keep\n"})
	p := registry.Project{Name: "sub", Path: filepath.Join(e.A, "sub")}
	res, err := PublishFeedback(context.Background(), e.deps, p, e.state, publishReq(publishKey, "Do the thing"))
	if err != nil {
		t.Fatal(err)
	}
	if !res.Committed {
		t.Fatalf("result = %+v, want a committed item", res)
	}
	if files := gitRun(t, e.origin, "ls-tree", "-r", "--name-only", "main"); !strings.Contains(files, "sub/items/S1") {
		t.Errorf("origin files = %q, want the slice write sub/items/S1", files)
	}
}

func TestPublishFeedbackRefusesAnUnreadyCheckout(t *testing.T) {
	cases := []struct {
		name, reason string
		setup        func(e *publishEnv)
	}{
		{"dirty", "uncommitted changes", func(e *publishEnv) {
			writeFile(e.t, filepath.Join(e.A, "scratch.txt"), "x\n")
		}},
		{"off main", "not on main", func(e *publishEnv) {
			gitRun(e.t, e.A, "checkout", "-q", "-b", "feature")
		}},
		{"no upstream", "no upstream", func(e *publishEnv) {
			gitRun(e.t, e.A, "branch", "--unset-upstream")
		}},
		{"local main ahead", "commits its upstream lacks", func(e *publishEnv) {
			writeFile(e.t, filepath.Join(e.A, "local.txt"), "local\n")
			gitRun(e.t, e.A, "add", "-A")
			gitRun(e.t, e.A, "commit", "-q", "-m", "local")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newPublishEnv(t)
			tc.setup(e)
			origin := gitRun(t, e.origin, "rev-parse", "main")
			head := gitRun(t, e.A, "rev-parse", "HEAD")
			_, err := PublishFeedback(context.Background(), e.deps, e.project(), e.state, publishReq(publishKey, "Do the thing"))
			if err == nil || !strings.Contains(err.Error(), tc.reason) {
				t.Fatalf("error = %v, want the reason %q", err, tc.reason)
			}
			if _, err := os.Stat(e.log); !os.IsNotExist(err) {
				t.Errorf("the slicer ran: %v", err)
			}
			if got := gitRun(t, e.origin, "rev-parse", "main"); got != origin {
				t.Errorf("origin moved to %s", got)
			}
			if got := gitRun(t, e.A, "rev-parse", "HEAD"); got != head {
				t.Errorf("HEAD moved to %s", got)
			}
		})
	}
}

func TestPublishFeedbackRetriesARejectedPush(t *testing.T) {
	e := newPublishEnv(t)
	// A second clone commits a change that its push holds until the first add.
	other := filepath.Join(e.root, "c")
	gitRun(t, e.root, "clone", "-q", e.origin, other)
	writeFile(t, filepath.Join(other, "other.txt"), "other\n")
	gitRun(t, other, "add", "-A")
	gitRun(t, other, "commit", "-q", "-m", "other")
	writeFile(t, e.hook, "git -C "+other+" push -q origin main\n")

	res, err := PublishFeedback(context.Background(), e.deps, e.project(), e.state, publishReq(publishKey, "Do the thing"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != PublishFiled || !res.Committed {
		t.Fatalf("result = %+v, want a filed and committed item after the retry", res)
	}
	if n := gitRun(t, e.origin, "rev-list", "--count", "main"); n != "3" {
		t.Errorf("origin holds %s commits, want 3: the init, the other clone's and the item's", n)
	}
	files := gitRun(t, e.origin, "ls-tree", "-r", "--name-only", "main")
	if !strings.Contains(files, "other.txt") || !strings.Contains(files, "items/S1") {
		t.Errorf("origin files = %q, want both commits' files", files)
	}
}

func TestPublishFeedbackRepeatNotesTheOpenSlice(t *testing.T) {
	e := newPublishEnv(t)
	e.pushFromA(map[string]string{
		"items/S1": `{"id":"S1","title":"Do the thing","status":"open","fields":{"key":"tool-feedback-ork-bbbbbbbb"}}` + "\n",
		"next":     "2\n",
	})
	res, err := PublishFeedback(context.Background(), e.deps, e.project(), e.state, publishReq(publishKey, "Do the thing"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != PublishNoted || res.ID != "S1" || !res.Committed {
		t.Fatalf("result = %+v, want a note on S1", res)
	}
	files := gitRun(t, e.origin, "ls-tree", "-r", "--name-only", "main")
	if strings.Contains(files, "items/S2") {
		t.Errorf("a slice was added: %q", files)
	}
	if note := gitRun(t, e.origin, "show", "main:notes/S1"); !strings.Contains(note, "repeat tool feedback") {
		t.Errorf("note = %q, want the repeat note", note)
	}
}

func TestPublishFeedbackExistingKeyMakesNoCommit(t *testing.T) {
	e := newPublishEnv(t)
	e.pushFromA(map[string]string{
		"items/S1":           `{"id":"S1","title":"Do the thing","status":"open","fields":{"key":"` + publishKey + `"}}` + "\n",
		"keys/" + publishKey: "S1\n",
		"next":               "2\n",
	})
	origin := gitRun(t, e.origin, "rev-parse", "main")
	res, err := PublishFeedback(context.Background(), e.deps, e.project(), e.state, publishReq(publishKey, "Do the thing"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != PublishHeld || res.ID != "S1" || res.Committed {
		t.Fatalf("result = %+v, want S1 held with no commit", res)
	}
	if got := gitRun(t, e.origin, "rev-parse", "main"); got != origin {
		t.Errorf("origin moved to %s", got)
	}
}

func TestLandingsTryAcquireTakesAFreeSlotOnly(t *testing.T) {
	var l Landings
	release, ok := l.TryAcquire("P")
	if !ok {
		t.Fatal("a free slot was refused")
	}
	if _, ok := l.TryAcquire("P"); ok {
		t.Fatal("a busy slot was taken")
	}
	if _, ok := l.TryAcquire("Q"); !ok {
		t.Fatal("another project's slot was refused")
	}
	release()
	if _, ok := l.TryAcquire("P"); !ok {
		t.Fatal("a freed slot was refused")
	}
}
