---
{
  "id": 1297,
  "title": "Spec draft of S1182 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1182-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "The title is largely delivered already by S950 and its follow-ups. I did not check why the reported s476 case was not flagged, because it is in the slicer checkout, outside this role's workspace.\n\nQuestion: What should S1182 still add, given that moved Files anchors are already flagged?\nOptions:\n1. Symbols in py, js, cs: name the current range of a cited Python, JavaScript or C# symbol on moved or changed anchors, as drafted.\n2. Also stale-at-write: option 1, plus flag an anchor whose named symbol lies outside it even when no later commit moved the lines.\n3. Close as covered: make no code change and close the slice as already done by S950 and its follow-ups.\nRecommend: 1 - it closes the visible gap for the reported language by reusing parsers ork already has.\nDecision key: briefs.anchor-drift-scope",
  "decision": "briefs.anchor-drift-scope = 1, symbols in py, js, cs: name the current range of a cited Python, JavaScript or C# symbol on moved or changed anchors, as drafted.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-17).",
  "refs": [
    "S1182"
  ],
  "history": [
    {
      "date": "2026-12-17",
      "event": "ask"
    },
    {
      "date": "2026-12-17",
      "event": "decide"
    }
  ]
}
---
