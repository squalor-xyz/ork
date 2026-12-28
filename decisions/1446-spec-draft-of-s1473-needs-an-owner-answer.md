---
{
  "id": 1446,
  "title": "Spec draft of S1473 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1473-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "recorded_by": "Claude (orchestrator)",
  "via": "standing delegation, ork session 2026-12-28",
  "created": "2026-12-28",
  "decided_at": "2026-12-28",
  "context": "Question: What should a moved line do when its Files bullet names no symbol, as in the reported S1064 case?\nThe S1064 bullet described \"the new line, failure and intro constants\" with no backticked name, so there is no named symbol to test. Why its diff base gave a wrong shift is not established. Open slice S1971 reports wrong shifted ranges too and may share that cause.\nOptions:\n1. annotate: keep the line and add the symbols the checkout now has at the written range, so the reader can see a disagreement\n2. aligned: drop the line when the written range starts and ends on whole declarations in the checkout and the shifted range does not\n3. named-only: print unnamed bullets as today and accept that the reported case is not covered\nRecommend: 1 - it covers the reported case and can never hide a real move, while option 2 can hide one by coincidence\nDecision key: briefs.anchor-drift-unnamed",
  "decision": "briefs.anchor-drift-unnamed: 1 annotate: keep the line and add the symbols the checkout now has at the written range.",
  "rationale": "Routine; delegate took the recommendation. It covers the reported case and cannot hide a real move.",
  "refs": [
    "S1473"
  ],
  "history": [
    {
      "date": "2026-12-28",
      "event": "ask"
    },
    {
      "date": "2026-12-28",
      "event": "decide"
    }
  ]
}
---
