---
{
  "id": 932,
  "title": "Where does ork dashboard --html write the all-projects page by default?",
  "status": "open",
  "key": "dashboard.static-location",
  "tags": [
    "stats"
  ],
  "asked_by": "claude",
  "created": "2026-12-04",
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
  "refs": [
    "924"
  ],
  "history": [
    {
      "date": "2026-12-04",
      "event": "ask"
    }
  ]
}
---
