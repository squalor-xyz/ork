---
{
  "id": 1072,
  "title": "Where does ork get the artifact slugs for the dashboard publish list?",
  "status": "decided",
  "key": "ui.dashboard-artifact-slugs",
  "asked_by": "Claude",
  "decided_by": "Jon",
  "recorded_by": "Claude",
  "via": "ork wave session 2026-12-08 AskUserQuestion",
  "created": "2026-12-08",
  "decided_at": "2026-12-08",
  "context": "S1589, adj 1063.",
  "options": [
    {
      "label": "registry",
      "summary": "Stored in ork's registry (dashboard_artifact, report_artifact); ork dashboard publish writes publish.json"
    },
    {
      "label": "flags",
      "summary": "Flags on every call"
    }
  ],
  "recommendation": {
    "label": "registry"
  },
  "decision": "registry",
  "rationale": "Jon chose: Stored in ork's registry",
  "refs": [
    "S1589"
  ],
  "history": [
    {
      "date": "2026-12-08",
      "event": "ask"
    },
    {
      "date": "2026-12-08",
      "event": "decide"
    }
  ]
}
---
