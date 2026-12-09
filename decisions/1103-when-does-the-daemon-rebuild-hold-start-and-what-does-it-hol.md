---
{
  "id": 1103,
  "title": "When does the daemon rebuild hold start, and what does it hold?",
  "status": "decided",
  "key": "selfhost.rebuild-hold-scope",
  "asked_by": "Jon Robbins",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (delegate)",
  "via": "interactive question, session 4df8d0a2",
  "created": "2026-12-09",
  "decided_at": "2026-12-09",
  "context": "S1638; Jon's AskUserQuestion answer of 2026-12-09 (Hold all, keep order).",
  "options": [
    {
      "label": "hold-all",
      "summary": "Hold every start and every next role from the moment a rebuild is pending; roles flush, the daemon restarts, queued runs resume in old order"
    },
    {
      "label": "build-first",
      "summary": "Build first, then hold (adj 797, adj 798)"
    }
  ],
  "recommendation": {
    "label": "hold-all"
  },
  "decision": "hold-all",
  "rationale": "Jon chose 'Hold all, keep order (Recommended)' in the owner question batch, 2026-12-09, session 4df8d0a2: hold everything while a restart is pending, including the next role of in-flight runs; roles flush, daemon restarts, queued runs resume in old order.",
  "supersedes": [
    797,
    798
  ],
  "refs": [
    "S1638",
    "S777"
  ],
  "history": [
    {
      "date": "2026-12-09",
      "event": "ask"
    },
    {
      "date": "2026-12-09",
      "event": "decide"
    },
    {
      "date": "2026-12-09",
      "event": "supersede",
      "note": "supersedes 797"
    },
    {
      "date": "2026-12-09",
      "event": "supersede",
      "note": "supersedes 798"
    }
  ]
}
---
