---
{
  "id": 1247,
  "title": "Spec draft of S1120 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1120-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "I recommend not approving these sections as work to run. The behavior already exists, so the draft changes nothing. The five focused tests named under Check passed on the main checkout. I did not run the closing commands. I could not check whether slicer-go S05 cited the file in a form ork reads, because that project is outside this workspace.\n\nQuestion: S1120 is already covered for run roles; retire it or widen it?\nOptions:\n1. Retire: retire S1120 as covered by S1487 and S1593, and review its twin S1118 the same way\n2. Widen: also name reference files written relative to the reference repo (such as src/slicer/jsonio.py), which needs a new design for where ork finds that repo\nRecommend: 1 - the reported file is named and copied when the slice cites it by a ../ or absolute path\nDecision key: roles.cited-reference-forms",
  "decision": "Retire S1120 as covered by S1487 and S1593",
  "rationale": "Jon chose the recommended option in an interactive question, answered 2026-12-16",
  "refs": [
    "S1120"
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
