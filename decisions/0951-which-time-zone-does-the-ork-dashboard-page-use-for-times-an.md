---
{
  "id": 951,
  "title": "Which time zone does the ork dashboard page use for times and day boundaries?",
  "status": "decided",
  "key": "ui.dashboard-time-zone",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "The page showed UTC; Jon is US Eastern.",
  "options": [
    {
      "label": "browser",
      "summary": "The page script formats times and groups days in the viewer's browser zone; no setting; without JavaScript the builder's zone"
    },
    {
      "label": "registry",
      "summary": "A global ork registry setting such as time_zone America/New_York"
    },
    {
      "label": "process",
      "summary": "The zone of the process that builds the page (TZ)"
    }
  ],
  "recommendation": {
    "label": "browser",
    "reasoning": "No setting to keep, right for every viewer."
  },
  "decision": "browser",
  "rationale": "Jon, session 1783f04d, 2026-12-04, interactive question prompt: picked 'Viewer's browser zone (Recommended)'.",
  "refs": [
    "S1203"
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
