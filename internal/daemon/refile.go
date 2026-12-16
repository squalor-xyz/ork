// SPDX-License-Identifier: GPL-3.0-or-later

package daemon

import (
	"context"
	"errors"
	"strings"

	"github.com/squalor-xyz/ork/internal/engine"
	"github.com/squalor-xyz/ork/internal/registry"
)

// refileWakeWarning tells the owner how to re-file a clash that a relay wake
// only reports, with the wake_refile switch off (S1821, adj 1220).
func refileWakeWarning(project string) string {
	return "ID clash with origin; run ork refile " + project
}

// refileProject runs the refile of a registered project under specMu, as a
// tracking commit does, because the refile writes slices and commits them.
func (d *Daemon) refileProject(ctx context.Context, proj registry.Project) (engine.RefileResult, error) {
	if err := d.waitSpecLock(ctx, proj.Name); err != nil {
		return engine.RefileResult{}, err
	}
	defer d.runs.specMu.Unlock()
	return engine.Refile(ctx, d.runDeps(proj), proj.Path)
}

// projectRefile is project.refile (S1821, adj 1158): `ork refile` with the
// switch on or off. A refile that refuses comes back as Refused, with nothing
// changed, and is not an error.
func (d *Daemon) projectRefile(ctx context.Context, p RefileParams) (*RefileResult, error) {
	if p.Project == "" {
		return nil, badParams(errors.New("project.refile needs a project"))
	}
	proj, err := d.registered(p.Project)
	if err != nil {
		return nil, err
	}
	res, err := d.refileProject(ctx, proj)
	var refused *engine.RefileRefused
	if errors.As(err, &refused) {
		return &RefileResult{Clash: res.Clash, Refused: refused.Causes}, nil
	}
	if err != nil {
		return nil, err
	}
	out := &RefileResult{Clash: res.Clash, Backup: res.Backup, Unlinked: res.Unlinked,
		Hash: res.Commit.Hash, Subject: res.Commit.Subject, Files: len(res.Commit.Files)}
	for _, it := range res.Refiled {
		out.Refiled = append(out.Refiled, RefileItem{Old: it.Old, New: it.New, Existing: it.Existing})
	}
	for _, it := range res.Asks {
		out.Asks = append(out.Asks, RefileItem{Old: it.Old, New: it.New, Existing: it.Existing})
	}
	return out, nil
}

// wakeRefile is the refile step of a wake (S1821, adj 1220). With the switch
// on it re-files a clash. With the switch off it only reports a clash, and it
// changes nothing. Its state is off when there is no clash.
func (d *Daemon) wakeRefile(ctx context.Context, proj registry.Project) WakeStep {
	if !proj.WakeRefile {
		clash, err := engine.RefileClash(ctx, d.runDeps(proj), proj.Path)
		if err != nil {
			return WakeStep{State: "error", Error: err.Error()}
		}
		if !clash {
			return WakeStep{State: "off"}
		}
		return WakeStep{State: "clash", Warning: refileWakeWarning(proj.Name)}
	}
	res, err := d.refileProject(ctx, proj)
	var refused *engine.RefileRefused
	if errors.As(err, &refused) {
		return WakeStep{State: "refused", Error: strings.Join(refused.Causes, "; ")}
	}
	if err != nil {
		return WakeStep{State: "error", Error: err.Error()}
	}
	if !res.Clash {
		return WakeStep{State: "off"}
	}
	return WakeStep{State: "refiled", Hash: res.Commit.Hash, Subject: res.Commit.Subject, Files: len(res.Commit.Files)}
}
