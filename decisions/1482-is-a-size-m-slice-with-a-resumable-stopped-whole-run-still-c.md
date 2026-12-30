---
{
  "id": 1482,
  "title": "Is a size M slice with a resumable stopped whole run still carved?",
  "status": "decided",
  "key": "launch.carve-stopped-run",
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "standing delegation, orchestrator session 2026-12-30",
  "created": "2026-12-30",
  "decided_at": "2026-12-30",
  "options": [
    {
      "label": "resume-whole",
      "summary": "do not carve while the item has a resumable stopped run; the start resumes it"
    },
    {
      "label": "carve",
      "summary": "carve anyway, and the slivers run in the worktree that holds the partial work"
    }
  ],
  "recommendation": {
    "label": "resume-whole",
    "reasoning": "It keeps the existing resume behaviour and does not mix a half-done whole run with slivers"
  },
  "decision": "resume-whole",
  "rationale": "It keeps the existing resume behaviour and does not mix a half-done whole run with slivers (routine recommendation taken under Jon's standing delegation; session 2026-12-30)",
  "refs": [
    "S2223"
  ],
  "history": [
    {
      "date": "2026-12-30",
      "event": "ask"
    },
    {
      "date": "2026-12-30",
      "event": "decide"
    }
  ]
}
---
