---
{
  "id": 925,
  "title": "Where do the all-projects dashboard rows come from?",
  "status": "decided",
  "key": "dashboard.data-source",
  "tags": [
    "stats"
  ],
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "via": "answer to a question batch, session 1783f04d",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "The hand-built page reads ork status --json and ork projects show NAME (cap). Some registered projects run with adj off.",
  "options": [
    {
      "label": "daemon-status",
      "summary": "the daemon's status (what ork status --json returns: runs, needs-you, held slices, open records, spec questions, active relays, vendors out), project caps from the registry, and landed runs from ork's run store; no new slicer or adj calls, so every registered project works, adj-off ones included"
    },
    {
      "label": "slicer-and-adj",
      "summary": "also call slicer and adj per project, as the per-project report does (adj 825)"
    }
  ],
  "recommendation": {
    "label": "daemon-status",
    "reasoning": "Works for every registered project with one daemon call."
  },
  "decision": "daemon-status",
  "rationale": "Jon, session 1783f04d, 2026-12-04, chose the data source: the daemon's project status (what ork status --json returns: runs, needs-you, held slices, caps, plus landed runs from the run store), no new slicer or adj calls, so it works for every registered project including adj-off ones. Caps live in the registry (registry.Project.Cap), not in the status reply.",
  "refs": [
    "924"
  ],
  "history": [
    {
      "date": "2026-12-04",
      "event": "ask"
    },
    {
      "date": "2026-12-04",
      "event": "decide"
    }
  ]
}
---
