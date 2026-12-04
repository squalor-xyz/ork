---
{
  "id": 914,
  "title": "Which per-render byte limit should the approval card use?",
  "status": "decided",
  "key": "ui.render-byte-cap",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-03",
  "decided_at": "2026-12-03",
  "context": "Question: Which per-render byte limit should the approval card use?\nOptions:\n1. raise to 64 KiB: set maxRenderBytes to 64 KiB, build the cut line from that constant, and update the prompt and docs as this slice's Implement specifies; the 24-file cap stays\n2. split help: keep 24 KiB and split the help fixture into two renders; this slice's steps would be rewritten\n3. shorten help: shorten ork help so help.txt fits in 24 KiB; this slice's steps would be rewritten\nRecommend: 1 - Implement already specifies it, help stays one command's output, and role reports already use 64 KiB\nDecision key: ui.render-byte-cap",
  "decision": "raise to 64 KiB: set maxRenderBytes to 64 KiB, build the cut line from that constant, and update the prompt and docs as this slice's Implement specifies; the 24-file cap stays",
  "rationale": "Answered in ork on 2026-12-04: Which per-render byte limit should the approval card use? (S977)",
  "refs": [
    "S977"
  ],
  "history": [
    {
      "date": "2026-12-03",
      "event": "ask"
    },
    {
      "date": "2026-12-03",
      "event": "decide"
    }
  ]
}
---
