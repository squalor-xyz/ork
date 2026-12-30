---
{
  "id": 1458,
  "title": "How does Glimmer get a trial on whole size M slices?",
  "status": "decided",
  "key": "roles.local-model.size-m-trial",
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "interactive question, ork orchestrator session 2026-12-29",
  "created": "2026-12-29",
  "decided_at": "2026-12-29",
  "context": "adj 1413 needs recorded passes before a size M row. ork carves every slice above size S before a local implementer runs it (adj 333, 338), so an override cannot test a whole M slice.",
  "options": [
    {
      "label": "counted-setting",
      "summary": "a project setting names a size and a number of runs; autopilot gives the next qualifying slices to the local rows whole, then stops and reports"
    },
    {
      "label": "run-flag",
      "summary": "a per-run flag skips the carving; the runs are launched by hand"
    },
    {
      "label": "keep-carving",
      "summary": "no change; M slices reach the local model only as size S slivers"
    }
  ],
  "recommendation": {
    "label": "counted-setting",
    "reasoning": "Autopilot runs it, it stops by itself, and later models and sizes can reuse it."
  },
  "decision": "counted-setting",
  "rationale": "Jon, 2026-12-29: 'yes, set up the size M trial', then 'Counted trial setting (Recommended)' and 'S2100 only, then new ones (Recommended)'. Three runs; carving (adj 338) stands outside the trial.",
  "narrowed_by": [
    {
      "id": 1475,
      "scope": "the trial ends after S2100; whole size M slices no longer go to the local model"
    }
  ],
  "refs": [
    "S2211",
    "S2100"
  ],
  "history": [
    {
      "date": "2026-12-29",
      "event": "ask"
    },
    {
      "date": "2026-12-29",
      "event": "decide"
    },
    {
      "date": "2026-12-30",
      "event": "narrow",
      "note": "by 1475: the trial ends after S2100; whole size M slices no longer go to the local model"
    }
  ]
}
---
