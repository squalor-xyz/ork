// SPDX-License-Identifier: GPL-3.0-or-later

// Package slicercli makes typed calls over the slicer CLI. Every call passes
// --root, and none reads slicer's files.
package slicercli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/squalor-xyz/ork/internal/clirun"
)

// Client calls the slicer CLI.
type Client struct {
	Bin     string        // binary name or path; empty means "slicer" found on PATH
	Timeout time.Duration // per-call deadline; zero means clirun.DefaultTimeout
}

func (c Client) call(args ...string) clirun.Call {
	bin := c.Bin
	if bin == "" {
		bin = "slicer"
	}
	return clirun.Call{Bin: bin, Args: args, Timeout: c.Timeout}
}

// PlanParallel runs `slicer plan-parallel --json --lean --root ROOT`. Exit 2
// with a plan on stdout is slicer's empty plan, not an error (S1941): nothing
// is placeable, so the waves are empty and the lists say why.
func (c Client) PlanParallel(ctx context.Context, root string) (*ParallelPlan, error) {
	call := c.call("plan-parallel", "--json", "--lean", "--root", root)
	res, err := clirun.Run(ctx, call)
	if err != nil {
		var exit *clirun.ExitError
		if !errors.As(err, &exit) || exit.Tool != nil || exit.Result.ExitCode != 2 {
			return nil, err
		}
		var plan ParallelPlan
		if json.Unmarshal(exit.Result.Stdout, &plan) != nil {
			return nil, err
		}
		return &plan, nil
	}
	var plan ParallelPlan
	if err := json.Unmarshal(res.Stdout, &plan); err != nil {
		return nil, fmt.Errorf("%s: decode output: %w", call, err)
	}
	return &plan, nil
}

// DepsOverlap runs `slicer deps --overlap ID... --json --lean --root ROOT`,
// which lists the paths each pair of the given items shares.
func (c Client) DepsOverlap(ctx context.Context, root string, ids ...string) (*Overlap, error) {
	args := append([]string{"deps", "--overlap"}, ids...)
	args = append(args, "--json", "--lean", "--root", root)
	var out Overlap
	if err := clirun.RunJSON(ctx, c.call(args...), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// List runs `slicer list --json --lean --root ROOT`.
func (c Client) List(ctx context.Context, root string) ([]Item, error) {
	var items []Item
	if err := clirun.RunJSON(ctx, c.call("list", "--json", "--lean", "--root", root), &items); err != nil {
		return nil, err
	}
	return items, nil
}

// Feedback runs `slicer feedback --json --lean --root ROOT` and returns the
// entries of the project's feedback log, oldest first as slicer lists them
// (S726, *proposed*). A log with no entries is an empty slice. ork never reads
// the log file.
func (c Client) Feedback(ctx context.Context, root string) ([]FeedbackEntry, error) {
	var out struct {
		Entries []FeedbackEntry `json:"entries"`
	}
	if err := clirun.RunJSON(ctx, c.call("feedback", "--json", "--lean", "--root", root), &out); err != nil {
		return nil, err
	}
	if out.Entries == nil {
		return []FeedbackEntry{}, nil
	}
	return out.Entries, nil
}

// ListChildren runs `slicer list --parent PARENT --json --lean --root ROOT`.
// The order is slicer's order for that parent (S62).
func (c Client) ListChildren(ctx context.Context, root, parent string) ([]Item, error) {
	var items []Item
	if err := clirun.RunJSON(ctx, c.call("list", "--parent", parent, "--json", "--lean", "--root", root), &items); err != nil {
		return nil, err
	}
	return items, nil
}

// ListAllChildren runs `slicer list --parent PARENT --all --json --lean --root
// ROOT`. Unlike ListChildren it keeps done and retired items, as a chain's
// earlier slivers are done once they are committed (S1590).
func (c Client) ListAllChildren(ctx context.Context, root, parent string) ([]Item, error) {
	var items []Item
	if err := clirun.RunJSON(ctx, c.call("list", "--parent", parent, "--all", "--json", "--lean", "--root", root), &items); err != nil {
		return nil, err
	}
	return items, nil
}

// ListAll runs `slicer list --all --json --lean --root ROOT`. Unlike List it
// keeps done and retired items (S215, *proposed*).
func (c Client) ListAll(ctx context.Context, root string) ([]Item, error) {
	var items []Item
	if err := clirun.RunJSON(ctx, c.call("list", "--all", "--json", "--lean", "--root", root), &items); err != nil {
		return nil, err
	}
	return items, nil
}

// Deps runs `slicer deps --json --lean --root ROOT` for unblocked items.
func (c Client) Deps(ctx context.Context, root string) ([]Item, error) {
	var items []Item
	if err := clirun.RunJSON(ctx, c.call("deps", "--json", "--lean", "--root", root), &items); err != nil {
		return nil, err
	}
	return items, nil
}

// ItemDeps runs `slicer deps ID --json --lean --root ROOT`.
func (c Client) ItemDeps(ctx context.Context, root, id string) (*ItemDeps, error) {
	var deps ItemDeps
	if err := clirun.RunJSON(ctx, c.call("deps", id, "--json", "--lean", "--root", root), &deps); err != nil {
		return nil, err
	}
	return &deps, nil
}

// Show runs `slicer show ID --json --lean --root ROOT`.
func (c Client) Show(ctx context.Context, root, id string) (*Detail, error) {
	if err := checkID("item", id); err != nil {
		return nil, err
	}
	var d Detail
	if err := clirun.RunJSON(ctx, c.call("show", id, "--json", "--lean", "--root", root), &d); err != nil {
		return nil, err
	}
	return &d, nil
}

// Goals runs `slicer goals --json --root ROOT`.
func (c Client) Goals(ctx context.Context, root string) (*Goals, error) {
	var g Goals
	if err := clirun.RunJSON(ctx, c.call("goals", "--json", "--root", root), &g); err != nil {
		return nil, err
	}
	return &g, nil
}

// GoalsLean runs `slicer goals --json --lean --root ROOT`: the goal and
// non-goal records with their titles and statuses (S383, *proposed*).
func (c Client) GoalsLean(ctx context.Context, root string) (*Goals, error) {
	var g Goals
	if err := clirun.RunJSON(ctx, c.call("goals", "--json", "--lean", "--root", root), &g); err != nil {
		return nil, err
	}
	return &g, nil
}

// RelayRuns runs `slicer relay-run list --json --lean [--active] --root ROOT`.
// With activeOnly, slicer lists only runs that have not ended and have had an
// event in the last 30 minutes, or have a waiting step.
func (c Client) RelayRuns(ctx context.Context, root string, activeOnly bool) ([]RelayRun, error) {
	args := []string{"relay-run", "list", "--json", "--lean"}
	if activeOnly {
		args = append(args, "--active")
	}
	args = append(args, "--root", root)
	var out struct {
		Runs []RelayRun `json:"runs"`
	}
	if err := clirun.RunJSON(ctx, c.call(args...), &out); err != nil {
		return nil, err
	}
	return out.Runs, nil
}

// Snapshot runs `slicer snapshot --json --lean --parts PARTS --root ROOT...`:
// one process that reads the named parts of every root. Slicer prints each
// project, and exits non-zero when any one has an error, so a reply that holds
// projects is returned with that project's Error set, and the others usable.
// An error is a call that failed as a whole, a reply of another schema
// version, or one whose project count differs from the roots.
func (c Client) Snapshot(ctx context.Context, roots, parts []string) (*SnapshotReply, error) {
	args := []string{"snapshot", "--json", "--lean", "--parts", strings.Join(parts, ",")}
	for _, r := range roots {
		args = append(args, "--root", r)
	}
	call := c.call(args...)
	res, err := clirun.Run(ctx, call)
	if err != nil {
		var exit *clirun.ExitError
		if !errors.As(err, &exit) || exit.Tool != nil {
			return nil, err
		}
		// A non-zero exit with no error envelope is a reply with project errors.
	}
	var reply SnapshotReply
	if jerr := json.Unmarshal(res.Stdout, &reply); jerr != nil {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%s: decode output: %w", call, jerr)
	}
	if reply.Schema != SnapshotSchema {
		return nil, fmt.Errorf("%s: snapshot schema %d, want %d", call, reply.Schema, SnapshotSchema)
	}
	if len(reply.Projects) != len(roots) {
		return nil, fmt.Errorf("%s: %d projects for %d roots", call, len(reply.Projects), len(roots))
	}
	return &reply, nil
}

// LastSpecWrite returns the newest edit or promote timestamp for an item.
func (c Client) LastSpecWrite(ctx context.Context, root, id string) (time.Time, bool, error) {
	if err := checkID("log", id); err != nil {
		return time.Time{}, false, err
	}
	var entries []LogEntry
	if err := clirun.RunJSON(ctx, c.call("log", "--item", id, "--action", "edit", "--action", "promote", "--limit", "1", "--json", "--lean", "--root", root), &entries); err != nil {
		return time.Time{}, false, err
	}
	if len(entries) == 0 {
		return time.Time{}, false, nil
	}
	wrote, err := time.Parse(time.RFC3339, entries[0].When)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("slicer log %s: %w", id, err)
	}
	return wrote, true, nil
}

// LastSectionWrite returns the newest write of section, including a promote
// which writes every section (S950).
func (c Client) LastSectionWrite(ctx context.Context, root, id, section string) (time.Time, bool, error) {
	if err := checkID("log", id); err != nil {
		return time.Time{}, false, err
	}
	var entries []LogEntry
	if err := clirun.RunJSON(ctx, c.call("log", "--item", id, "--action", "edit", "--action", "promote", "--limit", "200", "--json", "--lean", "--root", root), &entries); err != nil {
		return time.Time{}, false, err
	}
	for _, entry := range entries {
		if entry.Action != "promote" && !(entry.Action == "edit" && strings.EqualFold(entry.Note, section)) {
			continue
		}
		wrote, err := time.Parse(time.RFC3339, entry.When)
		if err != nil {
			return time.Time{}, false, fmt.Errorf("slicer log %s: %w", id, err)
		}
		return wrote, true, nil
	}
	return time.Time{}, false, nil
}

// StatusLog returns the status, add and retire entries of every item at or
// after since (S1504).
func (c Client) StatusLog(ctx context.Context, root string, since time.Time) ([]LogEntry, error) {
	var entries []LogEntry
	if err := clirun.RunJSON(ctx, c.call("log", "--action", "status", "--action", "add", "--action", "retire", "--since", since.UTC().Format(time.RFC3339), "--limit", "100000", "--json", "--lean", "--root", root), &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// RelayStats reads slicer's aggregate statistics, without caching or computing.
func (c Client) RelayStats(ctx context.Context, root, since string) (*RelayStats, error) {
	args := []string{"relay-run", "stats", "--json"}
	if since != "" {
		args = append(args, "--since", since)
	}
	args = append(args, "--root", root)
	var out RelayStats
	if err := clirun.RunJSON(ctx, c.call(args...), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// RelayStatsPerRun reads the per-run report inputs without changing RelayStats.
func (c Client) RelayStatsPerRun(ctx context.Context, root, since string) (*RelayReportStats, error) {
	args := []string{"relay-run", "stats", "--json"}
	if since != "" {
		args = append(args, "--since", since)
	}
	args = append(args, "--root", root)
	var out RelayReportStats
	if err := clirun.RunJSON(ctx, c.call(args...), &out); err != nil {
		return nil, err
	}
	return &out, nil
}
