---
{
  "id": 1376,
  "title": "Should the guard also deny a blind confirm when only spec-check findings remain?",
  "status": "decided",
  "key": "orchestrator.guard-findings",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Acceptance says the guard denies a blind confirm while \"open spec questions or findings\" remain. Implement step 3 says exit 3 only. A findings-only item exits 0 (`internal/cli/wave.go:854-857`), so the guard lets it through.\n\nQuestion: Should the guard also deny a blind confirm when only spec-check findings remain?\nOptions:\n1. [keep] Exit-3: deny when the questions call exits 3, as Implement step 3 says. A findings-only item exits 0 and is not denied.\n2. [change] Findings-too: parse the questions output and deny on any finding, not only exit 3.\nRecommend: 1 - it follows Implement step 3 and the exit-code rule the slice names; option 2 changes how the guard decides.\nDecision key: orchestrator.guard-findings",
  "decision": "1",
  "rationale": "Answered in ork on 2026-12-21: Should the guard also deny a blind confirm when only spec-check findings remain?",
  "refs": [
    "S1355"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    }
  ]
}
---
