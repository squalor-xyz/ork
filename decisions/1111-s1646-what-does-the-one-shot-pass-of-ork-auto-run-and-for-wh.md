---
{
  "id": 1111,
  "title": "S1646: what does the one-shot pass of ork auto run, and for which projects?",
  "status": "decided",
  "key": "launch.auto-one-shot",
  "asked_by": "Claude (spec-ahead)",
  "decided_by": "Jon Robbins",
  "via": "interactive question in the ork wave session, 2026-12-09",
  "created": "2026-12-09",
  "decided_at": "2026-12-09",
  "context": "Owner decision 2026-12-09 (S1646 notes): fold ork tick into ork auto; one loop, and a one-shot pass is an option of ork auto. The daemon's autopilot pass (internal/daemon/auto.go, autoPass) already runs, per project with auto on: the wake steps (file later findings, tracking commit, push), recovery of infra-stopped runs, refill within the slot caps, spec-ahead, then the dashboard publish pages and the handoff, every 10 minutes. Landing is done per run by auto_land, and the daemon already rebuilds itself when behind main for projects with auto_rebuild on (internal/daemon/build.go, checkRebuild; adj 464), after a landing and at start. What a tick adds is running that pass on demand and a short printed report. Open: the command shape, which projects a one-shot pass covers, and whether the pass also calls the rebuild check.",
  "options": [
    {
      "label": "pass-now",
      "summary": "ork auto pass [PROJECT] asks the daemon to run one autopilot pass now (the same steps, no new ones) for every project with auto on, or for the named one only if it has auto on, then prints the ork auto status lines; the rebuild stays with the owner and the existing rebuild check"
    },
    {
      "label": "pass-any",
      "summary": "as pass-now, but a named PROJECT runs one pass even with auto off (a one-time manual tick); with no PROJECT only auto-on projects"
    },
    {
      "label": "pass-rebuild",
      "summary": "as pass-now, plus a last step that calls the existing rebuild check (checkRebuild), so a daemon left behind main by a landing on another PC is rebuilt at the pass"
    }
  ],
  "recommendation": {
    "label": "pass-any",
    "reasoning": "It reuses autoPass unchanged and gives the owner a manual tick for a project not yet on the autopilot; the rebuild already has its own drain (S1638) and can be added later."
  },
  "decision": "pass-any",
  "rationale": "Jon chose 'Any named project (Recommended)' for S1646 on 2026-12-09.",
  "refs": [
    "S1646"
  ],
  "history": [
    {
      "date": "2026-12-09",
      "event": "ask"
    },
    {
      "date": "2026-12-09",
      "event": "amend",
      "note": "context, summary pass-rebuild",
      "was": {
        "context": "Owner decision 2026-12-09 (S1646 notes): fold ork tick into ork auto; one loop, and a one-shot pass is an option of ork auto. The daemon's autopilot pass (internal/daemon/auto.go, autoPass) already runs, per project with auto on: the wake steps (file later findings, tracking commit, push), recovery of infra-stopped runs, refill within the slot caps, spec-ahead, then the dashboard publish pages and the handoff, every 10 minutes. Landing is already done per run by auto_land. The tick steps it lacks: restarting a stale idle daemon (ork daemon restart --rebuild when status says behind main) and a short printed report. Open: the command shape, which projects a one-shot pass covers, and whether the rebuild step joins it.",
        "options": [
          {
            "label": "pass-rebuild",
            "summary": "as pass-now, plus a last step that starts the daemon rebuild when the build is behind main and no role is running"
          }
        ]
      }
    },
    {
      "date": "2026-12-09",
      "event": "decide"
    }
  ]
}
---
