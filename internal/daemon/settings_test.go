// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/ipc"
	"github.com/squalor-xyz/ork/internal/registry"
	"github.com/squalor-xyz/ork/internal/runrec"
)

func settingsCall(t *testing.T, d *Daemon, method, raw string) SettingsResult {
	t.Helper()
	var params json.RawMessage
	if raw != "" {
		params = json.RawMessage(raw)
	}
	got, err := d.handle(context.Background(), method, params)
	if err != nil {
		t.Fatalf("%s %s: %v", method, raw, err)
	}
	res, ok := got.(SettingsResult)
	if !ok {
		t.Fatalf("%s result: %#v", method, got)
	}
	return res
}

func TestSettingsSetSavesGlobalCapAndIdleMinutes(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	seedSetFixture(t, d)
	before, _ := registry.Load(d.registryPath())
	want := *before
	want.Projects = slices.Clone(before.Projects)

	res := settingsCall(t, d, MethodSettingsSet, `{"global_cap":6,"daemon_idle_minutes":15}`)
	want.GlobalCap, want.DaemonIdleMinutes = 6, 15
	after, err := registry.Load(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(*after, want) {
		t.Fatalf("both:\n got %+v\nwant %+v", *after, want)
	}
	if !reflect.DeepEqual(res, withOutDefaults(SettingsResult{GlobalCap: 6, DaemonIdleMinutes: 15, EffectiveGlobalCap: 6, EffectiveDaemonIdleMinutes: 15, FileAnswers: true})) {
		t.Fatalf("result %+v", res)
	}

	// One field alone leaves the other.
	settingsCall(t, d, MethodSettingsSet, `{"global_cap":3}`)
	want.GlobalCap = 3
	if after, _ = registry.Load(d.registryPath()); !reflect.DeepEqual(*after, want) {
		t.Fatalf("one field:\n got %+v\nwant %+v", *after, want)
	}

	// An unfinished run does not block a settings change.
	if _, err := store.Create(runrec.Record{ID: "a-run", Project: p.Name, State: runrec.StatePaused}); err != nil {
		t.Fatal(err)
	}
	settingsCall(t, d, MethodSettingsSet, `{"daemon_idle_minutes":20}`)
	want.DaemonIdleMinutes = 20
	if after, _ = registry.Load(d.registryPath()); !reflect.DeepEqual(*after, want) {
		t.Fatalf("with a run:\n got %+v\nwant %+v", *after, want)
	}

	// 0 clears.
	res = settingsCall(t, d, MethodSettingsSet, `{"global_cap":0,"daemon_idle_minutes":0}`)
	want.GlobalCap, want.DaemonIdleMinutes = 0, 0
	if after, _ = registry.Load(d.registryPath()); !reflect.DeepEqual(*after, want) {
		t.Fatalf("clear:\n got %+v\nwant %+v", *after, want)
	}
	if !reflect.DeepEqual(res, withOutDefaults(SettingsResult{EffectiveGlobalCap: 2, EffectiveDaemonIdleMinutes: 10, FileAnswers: true})) {
		t.Fatalf("cleared result %+v", res)
	}
	raw, _ := os.ReadFile(d.registryPath())
	if strings.Contains(string(raw), "global_cap") || strings.Contains(string(raw), "daemon_idle_minutes") {
		t.Fatalf("a cleared value was written:\n%s", raw)
	}
}

// owner and file_answers are file-level settings too (S314, *proposed*): the
// owner is stored as given, file_answers is stored only when it is off, and an
// empty owner or file_answers true clears the key.
func TestSettingsSetSavesOwnerAndFileAnswers(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	seedSetFixture(t, d)
	res := settingsCall(t, d, MethodSettingsSet, `{"owner":" Jon Robbins ","file_answers":false}`)
	if res.Owner != "Jon Robbins" || res.FileAnswers {
		t.Fatalf("result %+v", res)
	}
	f, err := registry.Load(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	if f.Owner != "Jon Robbins" || f.FileAnswers == nil || *f.FileAnswers {
		t.Fatalf("saved %q %v", f.Owner, f.FileAnswers)
	}
	if got := settingsCall(t, d, MethodSettingsGet, ""); got.Owner != "Jon Robbins" || got.FileAnswers {
		t.Fatalf("get %+v", got)
	}
	res = settingsCall(t, d, MethodSettingsSet, `{"owner":"","file_answers":true}`)
	if res.Owner != "" || !res.FileAnswers {
		t.Fatalf("cleared result %+v", res)
	}
	raw, _ := os.ReadFile(d.registryPath())
	if strings.Contains(string(raw), "owner") || strings.Contains(string(raw), "file_answers") {
		t.Fatalf("a cleared value was written:\n%s", raw)
	}
}

func TestSettingsSetRefusesAnOwnerThatIsNotOneLine(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	seedSetFixture(t, d)
	before, _ := os.ReadFile(d.registryPath())
	for _, raw := range []string{`{"owner":"a\nb"}`, `{"owner":"a\u0000b"}`} {
		_, err := d.handle(context.Background(), MethodSettingsSet, json.RawMessage(raw))
		var re *ipc.Error
		if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, "owner") {
			t.Errorf("%s: %v, want bad_params naming owner", raw, err)
		}
	}
	if after, _ := os.ReadFile(d.registryPath()); string(after) != string(before) {
		t.Fatalf("a refusal changed the registry:\n%s", after)
	}
}

func TestSettingsSetRefusesBadCalls(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	seedSetFixture(t, d)
	before, _ := os.ReadFile(d.registryPath())
	for raw, want := range map[string]string{
		`{}`:                         "sets no field",
		`{"global_cap":-1}`:          "global_cap",
		`{"daemon_idle_minutes":-2}`: "daemon_idle_minutes",
		`{"global_cap":2,"daemon_idle_minutes":-2}`: "daemon_idle_minutes",
		`{"cap":2}`: "unknown field",
	} {
		_, err := d.handle(context.Background(), MethodSettingsSet, json.RawMessage(raw))
		var re *ipc.Error
		if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, want) {
			t.Errorf("%s: %v, want bad_params naming %q", raw, err, want)
		}
	}
	after, _ := os.ReadFile(d.registryPath())
	if string(after) != string(before) {
		t.Fatalf("a refusal changed the registry:\n%s", after)
	}
}

func TestSettingsGetReportsEffectiveValues(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	if got := settingsCall(t, d, MethodSettingsGet, ""); !reflect.DeepEqual(got, withOutDefaults(SettingsResult{EffectiveGlobalCap: 2, EffectiveDaemonIdleMinutes: 10, FileAnswers: true})) {
		t.Fatalf("unset: %+v", got)
	}
	f, _ := registry.Load(d.registryPath())
	f.GlobalCap, f.DaemonIdleMinutes = 6, 25
	if err := registry.Save(d.registryPath(), f); err != nil {
		t.Fatal(err)
	}
	if got := settingsCall(t, d, MethodSettingsGet, ""); !reflect.DeepEqual(got, withOutDefaults(SettingsResult{GlobalCap: 6, DaemonIdleMinutes: 25, EffectiveGlobalCap: 6, EffectiveDaemonIdleMinutes: 25, FileAnswers: true})) {
		t.Fatalf("set: %+v", got)
	}
	// The wire names are the registry's keys.
	b, _ := json.Marshal(settingsCall(t, d, MethodSettingsGet, ""))
	if string(b) != `{"global_cap":6,"daemon_idle_minutes":25,"effective_global_cap":6,"effective_daemon_idle_minutes":25,"local_slot_cap":0,"effective_local_slot_cap":2,"file_answers":true,"effective_vendor_out_minutes":{"claude":60,"claude-local":60,"codex":120,"codex-local":60,"grok":60,"grok-local":60}}` {
		t.Fatalf("wire: %s", b)
	}
}

func TestSettingsOverTheSocket(t *testing.T) {
	e := newEnv(t)
	e.writeRegistry(t, 7, registry.Project{Name: "keep", Path: "/p/keep", Cap: 2})
	e.start(t)
	c := e.dial(t)
	cap6 := 6
	got, err := c.SetSettings(context.Background(), SetSettingsParams{GlobalCap: &cap6})
	if err != nil || !reflect.DeepEqual(got, withOutDefaults(SettingsResult{GlobalCap: 6, DaemonIdleMinutes: 7, EffectiveGlobalCap: 6, EffectiveDaemonIdleMinutes: 7, FileAnswers: true})) {
		t.Fatalf("set: %+v, %v", got, err)
	}
	saved, _ := registry.Load(e.regPath)
	if saved.GlobalCap != 6 || saved.DaemonIdleMinutes != 7 || saved.Projects[0].Cap != 2 {
		t.Fatalf("saved: %+v", saved)
	}
	if got, err = c.Settings(context.Background()); err != nil || got.GlobalCap != 6 || got.EffectiveDaemonIdleMinutes != 7 {
		t.Fatalf("get: %+v, %v", got, err)
	}
}

func TestRaisingTheGlobalCapStartsQueuedRuns(t *testing.T) {
	w := newWaveRig(t, 1, 0)
	first := w.start(t, "S1")
	second := w.start(t, "S2")
	w.expectStart(t, "S1")
	if second.State != runrec.StateQueued {
		t.Fatalf("second run state %q, want queued", second.State)
	}
	w.expectNoStart(t)

	// Raising the cap starts the queued run without another event.
	settingsCall(t, w.d, MethodSettingsSet, `{"global_cap":2}`)
	w.expectStart(t, "S2")

	// Lowering the cap stops nothing, and the lower cap holds a new run.
	settingsCall(t, w.d, MethodSettingsSet, `{"global_cap":1}`)
	third := w.start(t, "S3")
	w.expectNoStart(t)
	if third.State != runrec.StateQueued {
		t.Fatalf("third run state %q, want queued under the lowered cap", third.State)
	}
	for _, id := range []string{first.ID, second.ID} {
		r, err := w.store.Open(id)
		if err != nil {
			t.Fatal(err)
		}
		if st := r.Snapshot().State; runrec.IsFinal(st) || st == runrec.StateQueued {
			t.Errorf("run %s state %q after the cap was lowered, want it still running", id, st)
		}
	}
}

// dashboard_artifact is a file-level setting too (S1589; adj 1072): it is
// saved trimmed, carried by the result, cleared by "" and refused when it is
// not a lowercase UUID.
func TestSetSettingsDashboardArtifact(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	seedSetFixture(t, d)
	const slug = "0da1130e-cad2-468f-a6fc-5a1b6472695f"
	saved := func() string {
		f, err := registry.Load(d.registryPath())
		if err != nil {
			t.Fatal(err)
		}
		return f.DashboardArtifact
	}
	res := settingsCall(t, d, MethodSettingsSet, `{"dashboard_artifact":"`+slug+`"}`)
	if got := saved(); got != slug || res.DashboardArtifact != slug {
		t.Fatalf("saved %q, result %+v", got, res)
	}
	if got := settingsCall(t, d, MethodSettingsGet, ""); got.DashboardArtifact != slug {
		t.Fatalf("get %+v", got)
	}
	if b, _ := json.Marshal(res); !strings.Contains(string(b), `"dashboard_artifact":"`+slug+`"`) {
		t.Fatalf("wire: %s", b)
	}
	// Another field leaves the slug.
	if res = settingsCall(t, d, MethodSettingsSet, `{"global_cap":3}`); res.DashboardArtifact != slug || saved() != slug {
		t.Fatalf("another field: saved %q, result %+v", saved(), res)
	}

	before, _ := os.ReadFile(d.registryPath())
	_, err := d.handle(context.Background(), MethodSettingsSet, json.RawMessage(`{"global_cap":4,"dashboard_artifact":"not-a-slug"}`))
	var re *ipc.Error
	if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, "dashboard_artifact") {
		t.Fatalf("a bad slug: %v, want bad_params naming dashboard_artifact", err)
	}
	if after, _ := os.ReadFile(d.registryPath()); string(after) != string(before) {
		t.Fatalf("a refusal changed the registry:\n%s", after)
	}

	res = settingsCall(t, d, MethodSettingsSet, `{"dashboard_artifact":""}`)
	if res.DashboardArtifact != "" || saved() != "" {
		t.Fatalf("cleared: saved %q, result %+v", saved(), res)
	}
	if raw, _ := os.ReadFile(d.registryPath()); strings.Contains(string(raw), "dashboard_artifact") {
		t.Fatalf("a cleared value was written:\n%s", raw)
	}
	if res = settingsCall(t, d, MethodSettingsSet, `{"dashboard_artifact":" `+slug+` "}`); res.DashboardArtifact != slug || saved() != slug {
		t.Fatalf("padded: saved %q, result %+v", saved(), res)
	}
}

// withOutDefaults sets the effective vendor out minutes every settings result
// carries when nothing is stored: 60 for each vendor and 120 for codex
// (S1533; adj 1043).
func withOutDefaults(r SettingsResult) SettingsResult {
	r.EffectiveVendorOutMinutes = map[string]int{}
	for _, name := range vendorNames {
		r.EffectiveVendorOutMinutes[name] = 60
	}
	r.EffectiveVendorOutMinutes["codex"] = 120
	r.EffectiveLocalSlotCap = 2
	return r
}

// vendor_out_minutes is a file-level setting (S1533; adj 1043): it is stored,
// carried by the result with the effective length of every vendor, cleared by
// 0, refused for an unknown vendor or a negative number, and given to the
// daemon's shared Vendors, so the next automatic mark lasts that long.
func TestSetSettingsVendorOutMinutes(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	seedSetFixture(t, d)
	saved := func() map[string]int {
		f, err := registry.Load(d.registryPath())
		if err != nil {
			t.Fatal(err)
		}
		return f.VendorOutMinutes
	}
	marked := func(vendor string) time.Duration {
		t.Helper()
		at := time.Now().UTC()
		d.runs.deps.Vendors.Back(vendor)
		d.runs.deps.Vendors.MarkOut(vendor, "x", at)
		for _, out := range d.runs.deps.Vendors.Out() {
			if out.Vendor == vendor {
				return out.Until.Sub(at)
			}
		}
		t.Fatalf("%s is not out", vendor)
		return 0
	}
	if got := marked("codex"); got != 120*time.Minute {
		t.Fatalf("codex before any setting: %v", got)
	}

	res := settingsCall(t, d, MethodSettingsSet, `{"vendor_out_minutes":{"codex":45,"claude":30}}`)
	want := map[string]int{"codex": 45, "claude": 30}
	if got := saved(); !reflect.DeepEqual(got, want) || !reflect.DeepEqual(res.VendorOutMinutes, want) {
		t.Fatalf("saved %v, result %+v", got, res)
	}
	effective := withOutDefaults(SettingsResult{}).EffectiveVendorOutMinutes
	effective["codex"], effective["claude"] = 45, 30
	if !reflect.DeepEqual(res.EffectiveVendorOutMinutes, effective) {
		t.Fatalf("effective %v, want %v", res.EffectiveVendorOutMinutes, effective)
	}
	if got := settingsCall(t, d, MethodSettingsGet, ""); !reflect.DeepEqual(got.VendorOutMinutes, want) || !reflect.DeepEqual(got.EffectiveVendorOutMinutes, effective) {
		t.Fatalf("get %+v", got)
	}
	if got := marked("codex"); got != 45*time.Minute {
		t.Fatalf("codex after the setting: %v", got)
	}
	if got := marked("claude"); got != 30*time.Minute {
		t.Fatalf("claude after the setting: %v", got)
	}
	if got := marked("grok"); got != 60*time.Minute {
		t.Fatalf("grok after the setting: %v", got)
	}

	// Another field leaves the lengths; a later call merges keys and 0 removes one.
	if res = settingsCall(t, d, MethodSettingsSet, `{"global_cap":3}`); !reflect.DeepEqual(res.VendorOutMinutes, want) {
		t.Fatalf("another field: %+v", res)
	}
	res = settingsCall(t, d, MethodSettingsSet, `{"vendor_out_minutes":{"codex":0}}`)
	if got := saved(); !reflect.DeepEqual(got, map[string]int{"claude": 30}) || res.EffectiveVendorOutMinutes["codex"] != 120 || res.EffectiveVendorOutMinutes["claude"] != 30 {
		t.Fatalf("codex cleared: saved %v, result %+v", got, res)
	}
	if got := marked("codex"); got != 120*time.Minute {
		t.Fatalf("codex after 0: %v", got)
	}
	res = settingsCall(t, d, MethodSettingsSet, `{"vendor_out_minutes":{"claude":0}}`)
	if got := saved(); got != nil || res.VendorOutMinutes != nil {
		t.Fatalf("all cleared: saved %v, result %+v", got, res)
	}
	if raw, _ := os.ReadFile(d.registryPath()); strings.Contains(string(raw), "vendor_out_minutes") {
		t.Fatalf("a cleared value was written:\n%s", raw)
	}
	if got := marked("claude"); got != 60*time.Minute {
		t.Fatalf("claude after clearing: %v", got)
	}

	before, _ := os.ReadFile(d.registryPath())
	for raw, why := range map[string]string{
		`{"vendor_out_minutes":{"gemini":10}}`:          "gemini",
		`{"vendor_out_minutes":{"codex":-1}}`:           "codex",
		`{"global_cap":4,"vendor_out_minutes":{"x":1}}`: "x",
	} {
		_, err := d.handle(context.Background(), MethodSettingsSet, json.RawMessage(raw))
		var re *ipc.Error
		if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, "vendor_out_minutes") || !strings.Contains(re.Message, why) {
			t.Errorf("%s: %v, want bad_params naming vendor_out_minutes and %q", raw, err, why)
		}
	}
	if after, _ := os.ReadFile(d.registryPath()); string(after) != string(before) {
		t.Fatalf("a refusal changed the registry:\n%s", after)
	}
}

// local_slot_cap is a file-level setting (S2138; adj 1342): 0 or unset means
// DefaultLocalSlotCap, a set value is stored and reported, the daemon's shared
// Vendors admits that many local rounds at once, and a negative value is refused.
func TestSettingsLocalSlotCap(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	seedSetFixture(t, d)
	admits := func() int {
		t.Helper()
		var releases []func()
		for len(releases) < 10 {
			release, ok := d.runs.deps.Vendors.TryAcquire("claude-local")
			if !ok {
				break
			}
			releases = append(releases, release)
		}
		for _, release := range releases {
			release()
		}
		return len(releases)
	}
	saved := func() int {
		f, err := registry.Load(d.registryPath())
		if err != nil {
			t.Fatal(err)
		}
		return f.LocalSlotCap
	}

	res := settingsCall(t, d, MethodSettingsSet, `{"local_slot_cap":3}`)
	if res.LocalSlotCap != 3 || res.EffectiveLocalSlotCap != 3 || saved() != 3 || admits() != 3 {
		t.Fatalf("set 3: result %+v, saved %d, admits %d", res, saved(), admits())
	}
	if got := settingsCall(t, d, MethodSettingsGet, ""); got.LocalSlotCap != 3 || got.EffectiveLocalSlotCap != 3 {
		t.Fatalf("get: %+v", got)
	}

	// With the size at 3, the slot report and the blocked reason of a local run
	// name 3: three local slots are taken, and a fourth run waits for one.
	var holds []func()
	for range 3 {
		release, ok := d.runs.deps.Vendors.TryAcquire("claude-local")
		if !ok {
			t.Fatal("no local slot under a size of 3")
		}
		holds = append(holds, release)
	}
	cur, loadErr := registry.Load(d.registryPath())
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	waiting := runrec.Record{Lineup: map[string][]runrec.LineupEntry{engine.RoleImplementer: {{Vendor: "claude-local"}}}}
	d.runs.mu.Lock()
	reason := d.recordBlockedByLocked(cur, waiting, false)
	use := d.slotUseLocked(cur)
	d.runs.mu.Unlock()
	for _, release := range holds {
		release()
	}
	if reason != "local pool cap 3" || use.LocalCap != 3 || use.LocalUsed != 3 {
		t.Fatalf("blocked reason %q, slots %+v: want the cap of 3 named", reason, use)
	}

	res = settingsCall(t, d, MethodSettingsSet, `{"local_slot_cap":0}`)
	if res.LocalSlotCap != 0 || res.EffectiveLocalSlotCap != 2 || saved() != 0 || admits() != 2 {
		t.Fatalf("clear: result %+v, saved %d, admits %d", res, saved(), admits())
	}
	if raw, _ := os.ReadFile(d.registryPath()); strings.Contains(string(raw), "local_slot_cap") {
		t.Fatalf("a cleared value was written:\n%s", raw)
	}

	before, _ := os.ReadFile(d.registryPath())
	_, err := d.handle(context.Background(), MethodSettingsSet, json.RawMessage(`{"local_slot_cap":-1}`))
	var re *ipc.Error
	if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, "local_slot_cap must not be negative") {
		t.Fatalf("negative: %v, want bad_params naming local_slot_cap", err)
	}
	if after, _ := os.ReadFile(d.registryPath()); string(after) != string(before) {
		t.Fatalf("a refusal changed the registry:\n%s", after)
	}

	// A daemon that starts reads the stored value into its Vendors.
	f, err := registry.Load(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	f.LocalSlotCap = 3
	if err := registry.Save(d.registryPath(), f); err != nil {
		t.Fatal(err)
	}
	d.initRunManager()
	if got := admits(); got != 3 {
		t.Fatalf("admits after a start with local_slot_cap 3: %d", got)
	}
}

// A daemon that starts reads the stored vendor_out_minutes into its shared
// Vendors (S1533, step 6), and a registry that cannot be read leaves the defaults.
func TestDaemonStartLoadsStoredVendorOutMinutes(t *testing.T) {
	d, _, _ := runDaemon(t, nil)
	f, err := registry.Load(d.registryPath())
	if err != nil {
		t.Fatal(err)
	}
	f.VendorOutMinutes = map[string]int{"codex": 45, "claude": 20}
	if err := registry.Save(d.registryPath(), f); err != nil {
		t.Fatal(err)
	}
	lasts := func(vendor string) time.Duration {
		at := time.Now().UTC()
		d.runs.deps.Vendors.MarkOut(vendor, "x", at)
		for _, out := range d.runs.deps.Vendors.Out() {
			if out.Vendor == vendor {
				return out.Until.Sub(at)
			}
		}
		t.Fatalf("%s is not out", vendor)
		return 0
	}
	d.initRunManager()
	if got := lasts("codex"); got != 45*time.Minute {
		t.Fatalf("codex after a start: %v", got)
	}
	if got := lasts("claude"); got != 20*time.Minute {
		t.Fatalf("claude after a start: %v", got)
	}
	if err := os.WriteFile(d.registryPath(), []byte(`{"version": 3, "vendor_out_minutes": {"codex": -1}, "projects": []}`), 0o600); err != nil {
		t.Fatal(err)
	}
	d.initRunManager()
	if got := lasts("codex"); got != 120*time.Minute {
		t.Fatalf("codex with an unreadable registry: %v", got)
	}
}

// No run reads report_artifact, so projects.set saves it while a run is
// unfinished, as it saves ref_bundle (S1420; S1589, adj 1072).
func TestSetProjectReportArtifactWhileRunsAreUnfinished(t *testing.T) {
	d, store, p := runDaemon(t, nil)
	if _, err := store.Create(runrec.Record{ID: "a-run", Project: p.Name, State: runrec.StatePaused}); err != nil {
		t.Fatal(err)
	}
	const slug = "777070bd-5fa2-424d-aafc-b79ec2a6210d"
	var reply registry.Project
	call := func(value string) error {
		raw, _ := json.Marshal(map[string]any{"name": "p", "report_artifact": value})
		got, err := d.handle(context.Background(), MethodProjectsSet, setParams(t, string(raw)))
		if err == nil {
			reply = got.(SetProjectResult).Project
		}
		return err
	}
	saved := func() string {
		f, err := registry.Load(d.registryPath())
		if err != nil {
			t.Fatal(err)
		}
		return f.Projects[0].ReportArtifact
	}
	if err := call(slug); err != nil {
		t.Fatalf("set with an unfinished run: %v", err)
	}
	if got := saved(); got != slug || reply.ReportArtifact != slug {
		t.Fatalf("saved %q, replied %q", got, reply.ReportArtifact)
	}
	before, _ := os.ReadFile(d.registryPath())
	err := call(strings.ToUpper(slug))
	var re *ipc.Error
	if !errors.As(err, &re) || re.Code != CodeBadParams || !strings.Contains(re.Message, "report_artifact") {
		t.Fatalf("a bad slug: %v, want bad_params naming report_artifact", err)
	}
	if after, _ := os.ReadFile(d.registryPath()); string(after) != string(before) {
		t.Fatalf("a refusal changed the registry:\n%s", after)
	}
	if err := call(""); err != nil {
		t.Fatal(err)
	}
	if got := saved(); got != "" || reply.ReportArtifact != "" {
		t.Fatalf("cleared: saved %q, replied %q", got, reply.ReportArtifact)
	}
	if err := call(" " + slug + "\n"); err != nil || saved() != slug {
		t.Fatalf("padded: %v, saved %q", err, saved())
	}
}

// Raising a project's cap with projects.set, which is allowed while runs are
// unfinished (S265), starts the queued runs that now fit, as settings.set does.
func TestRaisingTheProjectCapStartsQueuedRuns(t *testing.T) {
	w := newWaveRig(t, 4, 1)
	w.start(t, "S1")
	second := w.start(t, "S2")
	w.expectStart(t, "S1")
	if second.State != runrec.StateQueued {
		t.Fatalf("second run state %q, want queued", second.State)
	}
	w.expectNoStart(t)
	request(t, w.d, MethodProjectsSet, `{"name":"p","cap":2}`)
	w.expectStart(t, "S2")
}
