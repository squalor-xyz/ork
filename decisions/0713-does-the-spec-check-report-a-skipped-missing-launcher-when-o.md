---
{
  "id": 713,
  "title": "Does the spec check report a skipped missing launcher when other rows remain?",
  "status": "decided",
  "key": "speccheck.missing-launcher-note",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "specChain drops out-vendor rows silently when others remain (S379).",
  "options": [
    {
      "label": "drop-silently",
      "summary": "drop the row; the PATH reason only when no row is left; no signature change"
    },
    {
      "label": "return-note",
      "summary": "specChain returns a note that callers show"
    }
  ],
  "recommendation": {
    "label": "drop-silently",
    "reasoning": "Recommended in the interactive question."
  },
  "decision": "drop-silently",
  "rationale": "Owner chose 'Drop silently' in an interactive question, relay session 8d711f67, 2026-11-29.",
  "refs": [
    "S324"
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
