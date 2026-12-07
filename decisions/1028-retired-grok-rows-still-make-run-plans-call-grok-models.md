---
{
  "id": 1028,
  "title": "Retired grok rows still make run plans call grok models",
  "status": "decided",
  "key": "vendors.grok-retired-rows-model",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-07",
  "decided_at": "2026-12-07",
  "context": "The retired rows still use `grok-*@latest`. A run plan resolves those models even when grok is marked out (`internal/daemon/modelcache.go`, `resolveEntries`). If `grok models` fails or lists no match after 2026-12-09, every plan whose chain holds such a row is refused.\n\nQuestion: Retired grok rows still make run plans call grok models\nOptions:\n1. pin-model: set the five retired rows to the pinned model grok-4.7 with slicer relay-roles, so no list command runs\n2. skip-in-plan: file a code slice so a run plan does not resolve rows of a vendor that is out\n3. leave: keep grok-*@latest and act only if a plan is refused after 2026-12-09\nRecommend: 1 - matrix-only, can be done before 2026-12-09, and the rows are retired anyway\nDecision key: vendors.grok-retired-rows-model",
  "decision": "pin-model",
  "rationale": "Answered in ork on 2026-12-07: Retired grok rows still make run plans call grok models",
  "refs": [
    "S374"
  ],
  "history": [
    {
      "date": "2026-12-07",
      "event": "ask"
    },
    {
      "date": "2026-12-07",
      "event": "decide"
    }
  ]
}
---
