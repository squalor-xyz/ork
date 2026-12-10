---
{
  "id": 1134,
  "title": "How should `ork show` tie each deny reason to its denied call?",
  "status": "decided",
  "key": "ui.show-deny-reason-label",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-10",
  "decided_at": "2026-12-10",
  "context": "Question: How should `ork show` tie each deny reason to its denied call?\nOptions:\n1. as-specced: keep `      reason: TEXT`, one per call that has a reason, in order\n2. numbered: print `      reason N: TEXT`, where N is the call's place on the denied line\n3. named: print `      CALL: TEXT`, using the call's DeniedFirst text, cut to fit\nRecommend: 2 - when a call has no reason, the reason lines can be matched to the wrong call; a number fixes that in a few columns\nDecision key: ui.show-deny-reason-label",
  "decision": "2",
  "rationale": "Answered in ork on 2026-12-10: How should `ork show` tie each deny reason to its denied call?",
  "refs": [
    "S1731"
  ],
  "history": [
    {
      "date": "2026-12-10",
      "event": "ask"
    },
    {
      "date": "2026-12-10",
      "event": "decide"
    }
  ]
}
---
