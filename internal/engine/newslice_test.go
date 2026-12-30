// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/clitest"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/slicercli"
)

func newsliceEnv(t *testing.T) (*publishEnv, NewSliceConfig) {
	t.Helper()
	e := newPublishEnv(t)
	e.deps.StateDir = e.state
	e.deps.Landings = &Landings{}
	e.deps.Now = func() time.Time { return time.Date(2026, 10, 30, 0, 0, 0, 0, time.UTC) }
	return e, NewSliceConfig{Project: e.project(), Title: "Title", Why: "Owner text", TempDir: e.root}
}

func TestFileNewSliceAddsThenPromotesAWhySection(t *testing.T) {
	e, c := newsliceEnv(t)
	id, existing, warning, err := FileNewSlice(context.Background(), e.deps, c)
	if err != nil || id != "S1" || existing || warning != "" {
		t.Fatalf("%s %v %v %q", id, existing, err, warning)
	}
	if got := originFile(t, e, "specs/S1.md"); got != "## Title\n\n### Why\n\nOwner text\n" {
		t.Fatalf("outline %q", got)
	}
}

func TestFileNewSliceFromANoteQuotesIt(t *testing.T) {
	e, c := newsliceEnv(t)
	c.Why = ""
	c.From = "S12"
	c.FromNote = 2
	id, _, _, err := FileNewSlice(context.Background(), e.deps, c)
	if err != nil || id != "S1" {
		t.Fatalf("%s %v", id, err)
	}
	got := originFile(t, e, "specs/S1.md")
	if !strings.Contains(got, "> second\n> next") || !strings.Contains(got, "Discovered from S12.") {
		t.Fatalf("outline %s", got)
	}
	log := readFile(t, e.log)
	if !strings.Contains(log, "show S12") {
		t.Fatalf("show did not run: %s", log)
	}
	if !strings.Contains(log, "--discovered-from S12") {
		t.Fatalf("add did not carry --discovered-from S12: %s", log)
	}
}

func TestFileNewSliceRefusals(t *testing.T) {
	for _, change := range []func(*NewSliceConfig){
		func(c *NewSliceConfig) { c.Title = " " }, func(c *NewSliceConfig) { c.Title = "a\nb" }, func(c *NewSliceConfig) { c.FromNote = 1 }, func(c *NewSliceConfig) { c.FromNote = -1 }, func(c *NewSliceConfig) { c.From = "S12"; c.FromNote = 3 }, func(c *NewSliceConfig) { c.Importance = 4 }, func(c *NewSliceConfig) { c.Urgency = -1 }, func(c *NewSliceConfig) { c.Effort = 4 }, func(c *NewSliceConfig) { c.Size = "XL" },
	} {
		f := clitest.Install(t, clitest.Route{Tool: "slicer", Args: []string{"show"}, Prefix: true, Stdout: `{"notes":["one"]}`})
		c := NewSliceConfig{Project: registry.Project{Path: t.TempDir()}, Title: "Title", TempDir: t.TempDir()}
		change(&c)
		if _, _, _, err := FileNewSlice(context.Background(), Deps{Slicer: slicercli.Client{Bin: f.Bin("slicer")}}, c); err == nil {
			t.Fatalf("accepted %+v", c)
		}
		for _, call := range f.Calls() {
			if call.Args[0] != "show" {
				t.Fatalf("wrote: %v", call)
			}
		}
	}
}

func TestFileNewSliceRetryDoesNotPromoteTwice(t *testing.T) {
	t.Run("complete", func(t *testing.T) {
		e, c := newsliceEnv(t)
		id, _, _, err := FileNewSlice(context.Background(), e.deps, c)
		if err != nil || id != "S1" {
			t.Fatalf("first %s %v", id, err)
		}
		id, existing, _, err := FileNewSlice(context.Background(), e.deps, c)
		if err != nil || id != "S1" || !existing {
			t.Fatalf("retry %s %v %v", id, existing, err)
		}
		promotes := 0
		for _, line := range strings.Split(readFile(t, e.log), "\n") {
			if strings.HasPrefix(line, "promote ") {
				promotes++
			}
		}
		if promotes != 1 {
			t.Fatalf("promote ran %d times, want 1", promotes)
		}
	})
	t.Run("failed promote files nothing then retries", func(t *testing.T) {
		e, c := newsliceEnv(t)
		writeFile(t, filepath.Join(e.root, "promote-fail"), "S1")
		before := originCount(t, e)
		_, _, _, err := FileNewSlice(context.Background(), e.deps, c)
		if err == nil || strings.Contains(err.Error(), "filed S1") {
			t.Fatalf("error %v", err)
		}
		if got := originCount(t, e); got != before {
			t.Fatalf("origin commits = %d, want %d (unchanged)", got, before)
		}
		if err := os.Remove(filepath.Join(e.root, "promote-fail")); err != nil {
			t.Fatal(err)
		}
		id, _, _, err := FileNewSlice(context.Background(), e.deps, c)
		if err != nil || id != "S1" {
			t.Fatalf("retry %s %v", id, err)
		}
	})
}

func TestFileNewSliceDescriptionAndIdentity(t *testing.T) {
	e, c := newsliceEnv(t)
	c.Why = ""
	c.Title = "  A   title  "
	if _, _, _, err := FileNewSlice(context.Background(), e.deps, c); err != nil {
		t.Fatal(err)
	}
	if got := originFile(t, e, "specs/S1.md"); got != "## A title\n\n### Why\n\nFiled in ork on 2026-10-30. No description was given.\n" {
		t.Fatalf("outline %s", got)
	}
	e.deps.Now = func() time.Time { return time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC) }
	if _, _, _, err := FileNewSlice(context.Background(), e.deps, c); err != nil {
		t.Fatal(err)
	}
	c.Title = "Different"
	FileNewSlice(context.Background(), e.deps, c)
	c.Why = "changed"
	FileNewSlice(context.Background(), e.deps, c)
	c.From = "S12"
	FileNewSlice(context.Background(), e.deps, c)
	c.FromNote = 1
	FileNewSlice(context.Background(), e.deps, c)
	c.Project.Path = filepath.Join(c.Project.Path, "other")
	if _, _, _, err := FileNewSlice(context.Background(), e.deps, c); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, line := range strings.Split(readFile(t, e.log), "\n") {
		if strings.HasPrefix(line, "add ") {
			words := strings.Fields(line)
			for i, w := range words {
				if w == "--key" {
					keys = append(keys, words[i+1])
				}
			}
		}
	}
	if len(keys) != 7 || keys[0] != keys[1] {
		t.Fatalf("unstable keys %v", keys)
	}
	seen := map[string]bool{keys[0]: true}
	for _, key := range keys[2:] {
		if seen[key] || !strings.HasPrefix(key, "ork-new-") || len(key) != 24 {
			t.Fatalf("identity %v", keys)
		}
		seen[key] = true
	}
	if got := originFile(t, e, "specs/S5.md"); !strings.Contains(got, "changed") || strings.Contains(got, "> first") {
		t.Fatalf("owner Why precedence: %s", got)
	}
}

func TestFileNewSliceKeepsWhyHeadingsAsText(t *testing.T) {
	e, c := newsliceEnv(t)
	c.Why = "## Context\n### X\n# T\n#### More\nplain # text"
	if _, _, _, err := FileNewSlice(context.Background(), e.deps, c); err != nil {
		t.Fatal(err)
	}
	got := originFile(t, e, "specs/S1.md")
	want := "## Title\n\n### Why\n\n ## Context\n ### X\n # T\n #### More\nplain # text\n"
	if got != want {
		t.Fatalf("heading text escaped incorrectly:\ngot %q\nwant %q", got, want)
	}
}

func TestFileNewSliceQuotedNoteHeadingsStayText(t *testing.T) {
	e, c := newsliceEnv(t)
	script, err := os.ReadFile(e.fake)
	if err != nil {
		t.Fatal(err)
	}
	script = []byte(strings.Replace(string(script), `"first"`, `"# T\n## Context\n### X"`, 1))
	if err := os.WriteFile(e.fake, script, 0700); err != nil {
		t.Fatal(err)
	}
	c.Why = ""
	c.From = "S12"
	c.FromNote = 1
	if _, _, _, err := FileNewSlice(context.Background(), e.deps, c); err != nil {
		t.Fatal(err)
	}
	got := originFile(t, e, "specs/S1.md")
	want := "## Title\n\n### Why\n\n> # T\n> ## Context\n> ### X\n\nDiscovered from S12.\n"
	if got != want {
		t.Fatalf("quoted note headings changed outline: %q", got)
	}
}
