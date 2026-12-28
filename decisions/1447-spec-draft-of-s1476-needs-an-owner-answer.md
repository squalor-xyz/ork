---
{
  "id": 1447,
  "title": "Spec draft of S1476 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1476-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "recorded_by": "Claude (orchestrator)",
  "via": "standing delegation, ork session 2026-12-28",
  "created": "2026-12-28",
  "decided_at": "2026-12-28",
  "context": "The title asks to allow these reads. The code has no rule specific to new files, and the likely denial is the decided 150-line cap (adj 382). The sections above are written for option 1. Options 2 and 3 would need them changed.\n\nQuestion: How should S1476 handle a local Read denied on a file the run created?\nOptions:\n1. clearer-denial: keep the cap and make the denial say the file may be read with offset and limit, with an example call\n2. exempt-new-files: let the implementer read files the run created up to a higher cap, which changes adj 382 and needs the hook to know which files are new\n3. close: drop the slice, since a read with offset and limit already works\nRecommend: 1 - it is a small change that keeps the decided cap and helps the model recover\nDecision key: roles.local-new-file-read",
  "decision": "roles.local-new-file-read: 1 clearer-denial: keep the cap and make the denial say the file may be read with offset and limit, with an example call.",
  "rationale": "Routine; delegate took the recommendation. It leaves adj 382's cap as it is; whether that cap still suits the current local model is a separate question for Jon.",
  "refs": [
    "S1476"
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
