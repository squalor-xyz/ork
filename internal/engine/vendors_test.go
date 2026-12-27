// SPDX-License-Identifier: GPL-3.0-or-later

package engine

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/squalor-xyz/ork/internal/runrec"
)

func TestReservedLocalRunSerializesItsLocalRoles(t *testing.T) {
	h := uiHarness(t, tuiFiles)
	h.deps.Vendors = NewVendors(nil)
	h.cfg.Lineup[RoleImplementer] = []runrec.LineupEntry{{Vendor: "claude-local", Model: "qwen", Effort: "medium"}}
	h.cfg.Lineup[RoleReviewer] = []runrec.LineupEntry{{Vendor: "codex-local", Model: "qwen", Effort: "medium"}}
	h.cfg.Lineup[RoleUI] = []runrec.LineupEntry{{Vendor: "grok-local", Model: "latest", Effort: "medium"}}
	started := make(chan string, 2)
	free := make(chan struct{}, 2)
	h.deps.Runner = contextRunner{run: func(ctx context.Context, req Request) (Result, error) {
		if req.Role == RoleReviewer || req.Role == RoleUI {
			started <- req.Role
			select {
			case <-ctx.Done():
				return Result{}, ctx.Err()
			case <-free:
			}
		}
		return defaultResult(req), nil
	}}
	e, err := New(context.Background(), h.deps, h.cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	done := make(chan error, 1)
	go func() { done <- e.Run(ctx) }()
	joined := false
	defer func() {
		cancel()
		if !joined {
			<-done
		}
		_ = e.Stop(context.Background(), "test cleanup")
	}()
	var first string
	select {
	case first = <-started:
	case <-ctx.Done():
		t.Fatal("no local review role started")
	}
	select {
	case second := <-started:
		t.Fatalf("reserved local roles overlapped: %s and %s", first, second)
	case <-time.After(60 * time.Millisecond):
	}
	free <- struct{}{}
	select {
	case second := <-started:
		if second == first {
			t.Fatal("same local role started twice")
		}
	case <-ctx.Done():
		t.Fatal("waiting local role did not use the released reservation")
	}
	free <- struct{}{}
	err = <-done
	joined = true
	rec := e.Snapshot()
	if err != nil || rec.State != runrec.StateAwaitingApproval || h.readReport(rec, "reviewer-1.md") != cleanReview || h.readReport(rec, "ui-1.md") != cleanReview {
		t.Fatalf("serialized local roles did not save both reports: %s, %v", rec.State, err)
	}
}

// S1503 (adj 1034): HeldLocal counts the slots held in the local pool only.
func TestVendorsHeldLocal(t *testing.T) {
	v := NewVendors(map[string]int{"codex": 1})
	if _, ok := v.TryAcquire("codex"); !ok {
		t.Fatal("no codex slot")
	}
	release, ok := v.TryAcquire("claude-local")
	if !ok {
		t.Fatal("no first local slot")
	}
	if _, ok := v.TryAcquire("claude-local"); !ok {
		t.Fatal("no second local slot")
	}
	if got := v.HeldLocal(); got != 2 {
		t.Errorf("HeldLocal() = %d after two local acquires, want 2", got)
	}
	release()
	if got := v.HeldLocal(); got != 1 {
		t.Errorf("HeldLocal() = %d after one release, want 1", got)
	}
	var none *Vendors
	if got := none.HeldLocal(); got != 0 {
		t.Errorf("nil HeldLocal() = %d, want 0", got)
	}
}

// S1405 (adj 1008): the three local launchers share two slots.
func TestLocalVendorsShareTwoSlots(t *testing.T) {
	v := NewVendors(map[string]int{"codex": 1})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var release []func()
	defer func() {
		for _, f := range release {
			f()
		}
	}()
	for _, vendor := range []string{"claude-local", "codex-local"} {
		f, waited, err := v.Acquire(ctx, vendor)
		if err != nil || waited {
			t.Fatalf("first two local slots: %s waited=%v err=%v", vendor, waited, err)
		}
		release = append(release, f)
	}
	for _, vendor := range []string{"claude", "codex", "grok"} {
		f, waited, err := v.Acquire(ctx, vendor)
		if err != nil || waited {
			t.Fatalf("frontier waits on local pool: %s waited=%v err=%v", vendor, waited, err)
		}
		f()
	}
	third := acquireAsync(ctx, v, "grok-local")
	mustNotReturn(t, third, "third mixed local role")
	release[0]()
	got := mustReturn(t, third, "third local role after release")
	if got.err != nil || !got.waited {
		t.Fatalf("third local slot: waited=%v err=%v", got.waited, got.err)
	}
	got.release()
}

// S2138 (adj 1342): SetLocalCap sets the local pool size, whose default is
// DefaultLocalSlotCap. A raised cap grants queued rounds at once; a lowered cap
// revokes nothing, and a new round waits until the held count is under the cap.
func TestVendorsLocalCapIsSettable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	v := NewVendors(nil)
	first, waited, err := v.Acquire(ctx, "claude-local")
	if err != nil || waited {
		t.Fatalf("first default local slot: waited=%v err=%v", waited, err)
	}
	second, waited, err := v.Acquire(ctx, "codex-local")
	if err != nil || waited {
		t.Fatalf("second default local slot: waited=%v err=%v", waited, err)
	}
	third := acquireAsync(ctx, v, "grok-local")
	mustNotReturn(t, third, "third local round under the default cap")

	v.SetLocalCap(3)
	got := mustReturn(t, third, "third local round after SetLocalCap(3)")
	if got.err != nil || !got.waited {
		t.Fatalf("third local round after a raise: waited=%v err=%v", got.waited, got.err)
	}
	if held := v.HeldLocal(); held != 3 {
		t.Fatalf("HeldLocal() = %d after the raise, want 3", held)
	}

	v.SetLocalCap(1)
	if held := v.HeldLocal(); held != 3 {
		t.Fatalf("HeldLocal() = %d after a lowered cap, want 3: a lowered cap revokes nothing", held)
	}
	fourth := acquireAsync(ctx, v, "claude-local")
	first()
	mustNotReturn(t, fourth, "local round with 2 held under a cap of 1")
	second()
	mustNotReturn(t, fourth, "local round with 1 held under a cap of 1")
	got.release()
	granted := mustReturn(t, fourth, "local round once the held count is 0")
	if granted.err != nil || !granted.waited {
		t.Fatalf("local round after the lowered cap: waited=%v err=%v", granted.waited, granted.err)
	}
	granted.release()

	v.SetLocalCap(0)
	if got := v.LocalCap(); got != DefaultLocalSlotCap {
		t.Fatalf("LocalCap() = %d after SetLocalCap(0), want %d", got, DefaultLocalSlotCap)
	}
	for i := range DefaultLocalSlotCap {
		if _, ok := v.TryAcquire("claude-local"); !ok {
			t.Fatalf("local slot %d refused under the restored default", i+1)
		}
	}
	if _, ok := v.TryAcquire("claude-local"); ok {
		t.Fatal("a local slot past the restored default was granted")
	}
}

// vendorClock is a clock the test moves by hand.
type vendorClock struct {
	mu sync.Mutex
	t  time.Time
}

func newVendorClock() *vendorClock {
	return &vendorClock{t: time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)}
}

func (c *vendorClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *vendorClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// acquireAsync starts an Acquire in a goroutine and reports its outcome.
type acquired struct {
	release func()
	waited  bool
	err     error
}

func acquireAsync(ctx context.Context, v *Vendors, vendor string) <-chan acquired {
	out := make(chan acquired, 1)
	go func() {
		release, waited, err := v.Acquire(ctx, vendor)
		out <- acquired{release, waited, err}
	}()
	return out
}

func mustNotReturn(t *testing.T, ch <-chan acquired, what string) {
	t.Helper()
	select {
	case got := <-ch:
		t.Fatalf("%s returned early: %+v", what, got)
	case <-time.After(60 * time.Millisecond):
	}
}

func mustReturn(t *testing.T, ch <-chan acquired, what string) acquired {
	t.Helper()
	select {
	case got := <-ch:
		return got
	case <-time.After(3 * time.Second):
		t.Fatalf("%s did not return", what)
		return acquired{}
	}
}

// waitForWaiters polls until the vendor has n waiters.
func waitForWaiters(t *testing.T, v *Vendors, vendor string, n int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for v.waiters(vendor) != n {
		if time.Now().After(deadline) {
			t.Fatalf("waiters(%s) = %d, want %d", vendor, v.waiters(vendor), n)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestVendorSlotsLimitHoldersPerVendorAndLeaveOthersAlone(t *testing.T) {
	v := NewVendors(map[string]int{"codex": 1})
	ctx := context.Background()
	first, waited, err := v.Acquire(ctx, "codex")
	if err != nil || waited {
		t.Fatalf("first codex slot: waited %v, err %v", waited, err)
	}
	second := acquireAsync(ctx, v, "codex")
	mustNotReturn(t, second, "the second codex slot")

	// Claude has no cap: any number of holders at once.
	boundedCtx, stop := context.WithTimeout(ctx, 2*time.Second) // a capped claude fails the test instead of hanging it
	defer stop()
	for i := range 5 {
		release, waited, err := v.Acquire(boundedCtx, "claude")
		if err != nil || waited {
			t.Fatalf("claude slot %d: waited %v, err %v", i, waited, err)
		}
		defer release()
	}
	mustNotReturn(t, second, "the second codex slot while claude holds slots")

	first()
	got := mustReturn(t, second, "the second codex slot after the release")
	if got.err != nil || !got.waited {
		t.Fatalf("second codex slot: waited %v, err %v", got.waited, got.err)
	}
	got.release()

	// Releasing twice frees one slot, not two.
	a, _, _ := v.Acquire(ctx, "codex")
	a()
	a()
	b, _, _ := v.Acquire(ctx, "codex")
	third := acquireAsync(ctx, v, "codex")
	mustNotReturn(t, third, "a codex slot after a double release")
	b()
	mustReturn(t, third, "a codex slot after the release").release()

	// A nil Vendors never blocks and remembers nothing.
	var none *Vendors
	for range 3 {
		release, waited, err := none.Acquire(ctx, "codex")
		if err != nil || waited {
			t.Fatalf("nil Vendors: waited %v, err %v", waited, err)
		}
		release()
	}
	none.MarkOut("codex", "x", time.Now())
	none.Back("codex")
	if none.IsOut("codex") || none.Out() != nil {
		t.Fatal("a nil Vendors remembers a vendor as out")
	}
}

func TestVendorSlotWaitersGoInArrivalOrderAndStopOnCancel(t *testing.T) {
	v := NewVendors(map[string]int{"codex": 1})
	ctx := context.Background()
	holder, _, _ := v.Acquire(ctx, "codex")

	cancelCtx, cancel := context.WithCancel(ctx)
	var order []acquired
	chans := make([]<-chan acquired, 3)
	// Waiter 0 and 2 stay; waiter 1 is cancelled while it waits.
	chans[0] = acquireAsync(ctx, v, "codex")
	waitForWaiters(t, v, "codex", 1)
	chans[1] = acquireAsync(cancelCtx, v, "codex")
	waitForWaiters(t, v, "codex", 2)
	chans[2] = acquireAsync(ctx, v, "codex")
	waitForWaiters(t, v, "codex", 3)

	cancel()
	cancelled := mustReturn(t, chans[1], "the cancelled waiter")
	if cancelled.err != context.Canceled || cancelled.release != nil {
		t.Fatalf("cancelled waiter: err %v, release set %v", cancelled.err, cancelled.release != nil)
	}
	waitForWaiters(t, v, "codex", 2)

	holder()
	first := mustReturn(t, chans[0], "the oldest waiter")
	order = append(order, first)
	mustNotReturn(t, chans[2], "the newest waiter while the oldest holds the slot")
	first.release()
	order = append(order, mustReturn(t, chans[2], "the newest waiter after the release"))
	order[1].release()
	for i, got := range order {
		if got.err != nil || !got.waited {
			t.Fatalf("waiter %d: waited %v, err %v", i, got.waited, got.err)
		}
	}
	// The cancelled waiter's place is free: both slots came back.
	last, waited, err := v.Acquire(ctx, "codex")
	if err != nil || waited {
		t.Fatalf("slot after the waiters: waited %v, err %v", waited, err)
	}
	last()
	if v.waiters("codex") != 0 {
		t.Fatalf("waiters left: %d", v.waiters("codex"))
	}
}

func TestVendorOutExpiresAfterSixtyMinutesAndBackClearsIt(t *testing.T) {
	clock := newVendorClock()
	v := NewVendors(nil).WithClock(clock.Now)
	at := clock.Now()
	// grok stands for a vendor with no own length (S1533: codex has one).
	v.MarkOut("grok", "You've hit your usage limit", at)
	v.MarkOut("claude", "limit", at.Add(time.Minute))
	for _, name := range []string{"zed", "alpha", "mid"} {
		v.MarkOut(name, "x", at)
	}
	if !v.IsOut("grok") || !v.IsOut("claude") || v.IsOut("other") {
		t.Fatal("marked vendors must be out and others not")
	}
	out := v.Out()
	var names []string
	for _, entry := range out {
		names = append(names, entry.Vendor)
	}
	if strings.Join(names, ",") != "alpha,claude,grok,mid,zed" {
		t.Fatalf("Out() must be sorted by vendor: %v", names)
	}
	for _, name := range []string{"zed", "alpha", "mid"} {
		v.Back(name)
	}
	if grok := out[2]; grok.Reason != "You've hit your usage limit" || !grok.Since.Equal(at) || !grok.Until.Equal(at.Add(VendorOutFor)) {
		t.Fatalf("grok entry: %+v", grok)
	}

	clock.Advance(59 * time.Minute)
	if !v.IsOut("grok") {
		t.Fatal("grok must be out at 59 minutes")
	}
	clock.Advance(time.Minute)
	if v.IsOut("grok") {
		t.Fatal("grok must be back at 60 minutes")
	}
	if !v.IsOut("claude") {
		t.Fatal("claude was marked a minute later and is still out")
	}
	if got := v.Out(); len(got) != 1 || got[0].Vendor != "claude" {
		t.Fatalf("an expired vendor must leave Out(): %+v", got)
	}

	v.Back("claude")
	if v.IsOut("claude") || len(v.Out()) != 0 {
		t.Fatal("Back must clear the mark")
	}

	// A second mark restarts the 60 minutes.
	first := clock.Now()
	v.MarkOut("grok", "again", first)
	clock.Advance(30 * time.Minute)
	v.MarkOut("grok", "once more", clock.Now())
	clock.Advance(45 * time.Minute)
	if !v.IsOut("grok") {
		t.Fatal("a repeated mark must restart the expiry")
	}
	if got := v.Out(); got[0].Reason != "once more" || !got[0].Since.Equal(first) || !got[0].Until.Equal(first.Add(30*time.Minute+VendorOutFor)) {
		t.Fatalf("the newest reason and expiry stand, and Since stays: %+v", got)
	}
}

// codexOutFor is how long an automatic mark of codex lasts with nothing stored
// (S1533; adj 1043): the tests that wait for codex to be back advance by it.
func codexOutFor() time.Duration {
	return time.Duration(VendorOutMinutes(nil, "codex")) * time.Minute
}

// TestVendorOutLastsPerVendorMinutes covers S1533 (adj 1043): the length of an
// automatic mark is per vendor, 120 for codex and 60 for the others, and the
// stored minutes replace it.
func TestVendorOutLastsPerVendorMinutes(t *testing.T) {
	clock := newVendorClock()
	v := NewVendors(nil).WithClock(clock.Now)
	at := clock.Now()
	lasts := func(vendor string) time.Duration {
		t.Helper()
		for _, entry := range v.Out() {
			if entry.Vendor == vendor {
				return entry.Until.Sub(entry.Since)
			}
		}
		t.Fatalf("%s is not out", vendor)
		return 0
	}

	v.MarkOut("codex", "x", at)
	v.MarkOut("claude", "x", at)
	if got := lasts("codex"); got != 120*time.Minute {
		t.Fatalf("codex default: %v", got)
	}
	if got := lasts("claude"); got != 60*time.Minute {
		t.Fatalf("claude default: %v", got)
	}

	// 0 means the default; a stored value applies to the next mark.
	v.Back("codex")
	v.Back("claude")
	v.SetOutMinutes(map[string]int{"claude": 30, "codex": 0})
	v.MarkOut("claude", "x", at)
	v.MarkOut("codex", "x", at)
	if got := lasts("claude"); got != 30*time.Minute {
		t.Fatalf("claude stored 30: %v", got)
	}
	if got := lasts("codex"); got != 120*time.Minute {
		t.Fatalf("codex stored 0 must be the default: %v", got)
	}

	// The stored map replaces the earlier one, and is cloned.
	v.Back("codex")
	v.Back("claude")
	stored := map[string]int{"codex": 45}
	v.SetOutMinutes(stored)
	stored["codex"] = 5
	v.MarkOut("codex", "x", at)
	v.MarkOut("claude", "x", at)
	if got := lasts("codex"); got != 45*time.Minute {
		t.Fatalf("codex stored 45: %v", got)
	}
	if got := lasts("claude"); got != 60*time.Minute {
		t.Fatalf("claude after the replace: %v", got)
	}

	// A renewed mark keeps the vendor's length.
	clock.Advance(10 * time.Minute)
	renewed := clock.Now()
	v.MarkOut("codex", "again", renewed)
	for _, entry := range v.Out() {
		if entry.Vendor == "codex" && !entry.Until.Equal(renewed.Add(45*time.Minute)) {
			t.Fatalf("renewed codex ends %v, want %v", entry.Until, renewed.Add(45*time.Minute))
		}
	}

	// An owner mark is not touched by MarkOut.
	v.Back("codex")
	if err := v.MarkOutOwner("codex", "owner", at); err != nil {
		t.Fatal(err)
	}
	v.MarkOut("codex", "x", clock.Now())
	if out := v.Out(); len(out) != 2 || out[1].Vendor != "codex" || !out[1].Owner || !out[1].Until.IsZero() || out[1].Reason != "owner" {
		t.Fatalf("an exit mark changed an owner mark: %+v", out)
	}

	// A nil *Vendors accepts SetOutMinutes.
	var none *Vendors
	none.SetOutMinutes(map[string]int{"codex": 1})
}

func TestVendorOutMinutesIsTheRuleOutForUses(t *testing.T) {
	stored := map[string]int{"claude": 30, "codex": 0, "zed": 7}
	for vendor, want := range map[string]int{"claude": 30, "codex": 120, "grok": 60, "zed": 7} {
		if got := VendorOutMinutes(stored, vendor); got != want {
			t.Errorf("VendorOutMinutes(%s) = %d, want %d", vendor, got, want)
		}
	}
	if got := VendorOutMinutes(nil, "codex"); got != 120 {
		t.Errorf("nil map codex = %d", got)
	}
}

// holders is how many slots of the vendor are held (for tests).
func (v *Vendors) holders(vendor string) int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.held[vendor]
}

func TestOwnerMarkHasNoExpiryAndBackReportsWhetherItWasOut(t *testing.T) {
	clock := newVendorClock()
	v := NewVendors(nil).WithClock(clock.Now)
	at := clock.Now()
	v.MarkOutOwner("codex", "marked out by the owner", at)
	out := v.Out()
	if len(out) != 1 || !out[0].Until.IsZero() || !out[0].Since.Equal(at) {
		t.Fatalf("an owner mark has no Until: %+v", out)
	}
	clock.Advance(100 * time.Hour)
	if !v.IsOut("codex") {
		t.Fatal("an owner mark must hold until back")
	}
	// A rate-limit exit does not turn it into an expiring mark, nor change it.
	v.MarkOut("codex", "usage limit", clock.Now())
	if out := v.Out(); len(out) != 1 || !out[0].Until.IsZero() || out[0].Reason != "marked out by the owner" || !out[0].Since.Equal(at) {
		t.Fatalf("an exit mark changed an owner mark: %+v", out)
	}
	clock.Advance(100 * time.Hour)
	if !v.IsOut("codex") {
		t.Fatal("the owner mark expired after an exit mark")
	}
	if was, _ := v.Back("codex"); !was {
		t.Fatal("Back must say the vendor was out")
	}
	if again, _ := v.Back("codex"); again {
		t.Fatal("Back must say a vendor that is not out was not out")
	}
	if other, _ := v.Back("claude"); other {
		t.Fatal("Back must say a vendor that is not out was not out")
	}

	// An owner mark replaces an exit mark: it holds until back, with its own reason and time.
	v.MarkOut("codex", "usage limit", clock.Now())
	clock.Advance(10 * time.Minute)
	v.MarkOutOwner("codex", "credits tomorrow", clock.Now())
	clock.Advance(100 * time.Hour)
	if out := v.Out(); len(out) != 1 || !out[0].Until.IsZero() || out[0].Reason != "credits tomorrow" {
		t.Fatalf("owner mark over an exit mark: %+v", out)
	}

	// An exit mark that ran out is not "was out".
	w := NewVendors(nil).WithClock(clock.Now)
	w.MarkOut("codex", "x", clock.Now())
	clock.Advance(codexOutFor())
	if was, _ := w.Back("codex"); was {
		t.Fatal("Back on an expired mark must say the vendor was not out")
	}
}
