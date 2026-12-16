---
{
  "id": 1245,
  "title": "Spec draft of S1118 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1118-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "S1118 looks already delivered by S1487 (adj 1029) and S1593 (adj 1079), both done after the 2026-12-04 report. I ran TestCitedPathsFinds, TestCitedCopyIsNamedInBrief and TestCitedCopyGoesToEveryVendor in the main checkout, and all three passed. I did not run the other Check commands.\n\nI did not read the slicer-go S05 slice, so I don't know how it wrote the path. A name with no leading ../ or slash, such as slicer/src/slicer/jsonio.py, is not picked up. From reading `citedPaths`, neither is a path written without backticks in a section other than Why.\n\nQuestion: Should S1118 be closed as already covered by S1487 and S1593?\nOptions:\n1. Close as covered: retire S1118 without a run; a port slice cites its Python file in backticks with a ../ path.\n2. Widen detection: also pick up unquoted paths in Implement, which widens what adj 1029 grants and needs new spec sections.\n3. Run as verification: keep S1118 open and run the no-change sections above.\nRecommend: 1 - the requested behavior exists and is tested, and a run with no diff adds nothing.\nDecision key: roles.port-reference-naming",
  "decision": "Retire S1118 as covered by S1487 and S1593",
  "rationale": "Jon chose the recommended option in an interactive question, answered 2026-12-16",
  "refs": [
    "S1118"
  ],
  "history": [
    {
      "date": "2026-12-16",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "decide"
    }
  ]
}
---
