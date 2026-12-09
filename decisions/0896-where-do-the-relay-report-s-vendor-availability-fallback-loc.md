---
{
  "id": 896,
  "title": "Where do the relay report's vendor availability, fallback, local trial and running-state rows come from?",
  "status": "decided",
  "key": "stats.report-run-rows",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-03",
  "decided_at": "2026-12-03",
  "context": "S915 adds the rows the hand-built relay page gained on 2026-12-02; the landed S839 builder reads only slicer (adj 825) and never reads the ledger or run records.",
  "options": [
    {
      "label": "run-records",
      "summary": "relayreport.Build takes the project's run records; the daemon passes its store's, the CLI reads the run store read-only (no daemon needed); the docs/boundaries.md:14 carve-out grows to name these rows. Covers only the runs ork keeps (state.runs-retention)."
    },
    {
      "label": "daemon-fold",
      "summary": "a new daemon method folds the rows (as stats.usage, S386); ork stats --report then needs the daemon running."
    },
    {
      "label": "drop",
      "summary": "the report stays slicer-only (adj 825); these rows stay in the hand-built page."
    }
  ],
  "recommendation": {
    "label": "run-records",
    "reasoning": "Vendor exits, fallbacks and claude-local attempts exist only in ork's run records (slicer steps carry vendor and model but no exit class); S727 set the carve-out precedent at docs/boundaries.md:14, and docs/guide.md:1383 says the report command needs no daemon."
  },
  "decision": "run-records",
  "rationale": "Jon answered an interactive question, session 1783f04d, 2026-12-03: chose 'Run records (Recommended)'",
  "refs": [
    "S915"
  ],
  "history": [
    {
      "date": "2026-12-03",
      "event": "ask"
    },
    {
      "date": "2026-12-03",
      "event": "decide"
    }
  ]
}
---
