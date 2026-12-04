---
{
  "id": 932,
  "title": "Where does ork dashboard --html write the all-projects page by default?",
  "status": "decided",
  "key": "dashboard.static-location",
  "tags": [
    "stats"
  ],
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "adj 831 puts the per-project report in $XDG_STATE_HOME/ork/reports/<sha256 of project>/ with --out DIR for a copy (relayreport.Dir).",
  "options": [
    {
      "label": "state-reports-all",
      "summary": "$XDG_STATE_HOME/ork/reports/all/dashboard.json and dashboard.html; a hex sha256 directory can never be named all; --out DIR for a copy"
    },
    {
      "label": "out-required",
      "summary": "--html needs --out DIR for the all-projects page"
    }
  ],
  "recommendation": {
    "label": "state-reports-all",
    "reasoning": "Follows adj 831 and needs no flag; no collision with hashed project directories."
  },
  "decision": "state-reports-all",
  "rationale": "Jon, session 1783f04d, 2026-12-04, interactive question prompt: picked 'State dir, reports/all (Recommended)'.",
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
