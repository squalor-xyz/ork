---
{
  "id": 1186,
  "title": "What should happen to the handoff-resume fixture?",
  "status": "decided",
  "key": "ui.handoff-resume-fixture",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Context: `handoff-resume` already exists (`internal/cli/render_test.go:152`, added by S1620), so the slice's `handoff-resume` part is already in place. Only `handoff-save` was new, and it is done.\n\nQuestion: What should happen to the handoff-resume fixture?\nOptions:\n1. keep: leave the S1620 handoff-resume fixture as it is\n2. extend: add the spec's two-line question and a vendor-out line to it, keep its other data\n3. replace: set its data to the spec's values (saved 2026-12-08 14:17 UTC, round 2, 2 of 3 cloud and 1 of 2 local)\nRecommend: 2 - it already shows the four acceptance rows; a two-line question and the vendor-out line are the only spec rows it lacks\nDecision key: ui.handoff-resume-fixture",
  "decision": "2",
  "rationale": "Answered in ork on 2026-12-15: What should happen to the handoff-resume fixture?",
  "refs": [
    "S1606"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    },
    {
      "date": "2026-12-15",
      "event": "decide"
    }
  ]
}
---
