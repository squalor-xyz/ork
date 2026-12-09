// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/registry"
)

func TestDashboardPublishBuildsPagesAndList(t *testing.T) {
	d, _, proj := runDaemon(t, nil)
	d.cfg.Clock = &fakeClock{}
	autoEdit(t, d, func(f *registry.File) {
		f.DashboardArtifact = "ork-dash"
		f.Projects[0].ReportArtifact = "ork-report"
	})
	dir := filepath.Join(t.TempDir(), "publish")
	// A list from an earlier build goes first.
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "publish.json"), []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}

	list, err := d.dashboardPublish(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if list == nil {
		t.Fatal("no list")
	}
	want := &PublishList{BuiltAt: "2026-10-19T12:00:00Z", Pages: []PublishPage{
		{Page: "all", Slug: "ork-dash", As: "index.html", Path: filepath.Join(dir, "all", "dashboard.html")},
		{Page: "project", Project: proj.Name, Slug: "ork-report", As: "index.html", Path: filepath.Join(dir, "projects", proj.Name, "relay-report.html")},
	}}
	if !reflect.DeepEqual(list, want) {
		t.Errorf("list = %+v\nwant %+v", list, want)
	}
	for _, page := range want.Pages {
		if info, err := os.Stat(page.Path); err != nil || info.Size() == 0 {
			t.Errorf("page %s: %v", page.Path, err)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "publish.json"))
	if err != nil {
		t.Fatal(err)
	}
	wantJSON, _ := json.MarshalIndent(want, "", "  ")
	if string(data) != string(wantJSON)+"\n" {
		t.Errorf("publish.json:\n%s\nwant:\n%s", data, wantJSON)
	}
	if _, err := time.Parse(time.RFC3339, list.BuiltAt); err != nil {
		t.Errorf("built_at %q: %v", list.BuiltAt, err)
	}
}

// With no artifact slug set the build writes nothing and returns no list, and an
// older list is gone.
func TestDashboardPublishWithNoArtifactWritesNothing(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	dir := filepath.Join(t.TempDir(), "publish")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "publish.json"), []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	list, err := d.dashboardPublish(context.Background(), dir)
	if err != nil || list != nil {
		t.Fatalf("list %+v, err %v; want neither", list, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("the build left %d entries in %s", len(entries), dir)
	}
}
