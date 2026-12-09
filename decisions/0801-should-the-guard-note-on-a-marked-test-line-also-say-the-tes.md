---
{
  "id": 801,
  "title": "Should the guard note on a marked Test line also say the test asserts that something does not happen?",
  "status": "decided",
  "key": "base-overlays.negative-only-note",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S775: negative-only tests pass on revert by design; the guard note says it guards against over-skipping.",
  "options": [
    {
      "label": "broaden",
      "summary": "reword baseOverlayGuardNote to cover negative-only tests; update S682 tests and design.md"
    },
    {
      "label": "keep",
      "summary": "only the role prompts change"
    }
  ],
  "recommendation": {
    "label": "broaden",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "broaden",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S775"
  ],
  "history": [
    {
      "date": "2026-11-30",
      "event": "ask"
    },
    {
      "date": "2026-11-30",
      "event": "decide"
    }
  ]
}
---
