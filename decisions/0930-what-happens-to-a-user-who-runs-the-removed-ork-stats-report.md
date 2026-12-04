---
{
  "id": 930,
  "title": "What happens to a user who runs the removed ork stats --report or --serve flags?",
  "status": "decided",
  "key": "dashboard.old-flags",
  "tags": [
    "stats"
  ],
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "adj 927 removes ork stats --report [--html|--out|--release] and ork stats --serve [--addr]. Scripts and notes (human-checks-todo.md:527, .scratch/DASHBOARD.md) still name them.",
  "options": [
    {
      "label": "error-one-release",
      "summary": "for v1.4 the flags parse but exit 2 with one line naming the replacement, e.g. 'ork stats --serve was removed; run ork dashboard --project NAME'; v1.5 drops them so they are unknown flags"
    },
    {
      "label": "remove-now",
      "summary": "drop the flags; flag.Parse reports them as unknown flags"
    }
  ],
  "recommendation": {
    "label": "error-one-release",
    "reasoning": "One release of a clear pointer costs a few lines and saves a confused owner; the error is a usage error (exit 2), not a working alias."
  },
  "decision": "error-one-release",
  "rationale": "Jon, session 1783f04d, 2026-12-04, interactive question prompt: picked 'Error for one release (Recommended)'.",
  "refs": [
    "927"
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
