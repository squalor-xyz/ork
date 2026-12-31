---
{
  "id": 1522,
  "title": "Spec draft of S1603 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1603-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-31",
  "context": "Question: Retire S1603, which you closed on 2026-12-08 but slicer still lists as open?\nIf you reopen it, the sections above need a new draft: they describe no work. The likely change is small (size S, effort 2) in `internal/engine`: treat a chain of one or a lone sliver as a batched last sliver when an earlier sibling is done. It would also change what `TestLoneSliverIsUnchanged` pins.\nOptions:\n1. Retire: follow adj 1078, retire S1603 and change nothing.\n2. Reopen: supersede adj 1078 and have S1603 drafted again as a code change.\nRecommend: 1 - you already decided this, and I found no later decision that changes it.",
  "refs": [
    "S1603"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    }
  ]
}
---
