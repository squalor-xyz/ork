---
{
  "id": 707,
  "title": "Do the S253 Wave 6 friction notes belong in this slice?",
  "status": "decided",
  "key": "release.notes-guard-scope",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S253 carries a release_notes guard plus Wave 6 friction notes (gate resume, plan-mode gate report, sandbox rm/scripts).",
  "options": [
    {
      "label": "guard-only",
      "summary": "only the release_notes workflow guard; friction notes go to separate slices"
    },
    {
      "label": "gate-fixes",
      "summary": "also change gate resume or plan-mode handling"
    },
    {
      "label": "sandbox-rules",
      "summary": "also change implementer sandbox rules for rm and scripts"
    }
  ],
  "recommendation": {
    "label": "guard-only",
    "reasoning": "Recommended in the interactive question."
  },
  "decision": "guard-only",
  "rationale": "Owner chose 'Guard only' in an interactive question, relay session 8d711f67, 2026-11-29.",
  "refs": [
    "S253"
  ],
  "history": [
    {
      "date": "2026-11-29",
      "event": "ask"
    },
    {
      "date": "2026-11-29",
      "event": "decide"
    }
  ]
}
---
