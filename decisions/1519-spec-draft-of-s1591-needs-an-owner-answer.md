---
{
  "id": 1519,
  "title": "Spec draft of S1591 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1591-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-31",
  "context": "Question: How should S1591 get the slicer contract change requested?\nI could not read slicer-go's backlog from this run, so it may already hold such an item. `slicer find sliver` on the Python slicer showed no open item for it.\nOptions:\n1. Owner files: the owner files the item in slicer-go, and this slice records its id in docs/design.md.\n2. Agent files: the owner approves the agent adding the item to slicer-go, then this slice records its id.\n3. Retire: close S1591 with no upstream ask and keep only the recorded difference (adj 1067).\nRecommend: 1 - the slice's Goal already says the owner files it, and it needs no write to another repository by an agent.\nDecision key: boundary.sliver-contract-ask",
  "refs": [
    "S1591"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    }
  ]
}
---
