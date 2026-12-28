---
{
  "id": 1444,
  "title": "Spec draft of S1470 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1470-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-28",
  "context": "S1470 appears to be already done by S1564. I ran the three focused tests above on main and all passed. I did not run the closing commands. S1472 and S1527 have titles and evidence for the same problem, so the answer likely applies to them too.\n\nQuestion: S1470 is already covered by S1564; what should happen to it?\nOptions:\n1. Retire: retire S1470 as covered by S1564 (adj 1096) without a run, and do the same for S1472 and S1527\n2. Verify only: keep the drafted sections and run the slice with no code change\n3. Close the edge case: respec S1470 to also drop a saved quoted entry when the registry and slicer check commands differ\nRecommend: 1 - the reported fix has landed, a run with no changes adds nothing, and the edge case has not been observed",
  "refs": [
    "S1470"
  ],
  "history": [
    {
      "date": "2026-12-28",
      "event": "ask"
    }
  ]
}
---
