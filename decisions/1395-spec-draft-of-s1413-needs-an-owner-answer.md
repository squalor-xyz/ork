---
{
  "id": 1395,
  "title": "Spec draft of S1413 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1413-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-21",
  "created": "2026-12-21",
  "decided_at": "2026-12-21",
  "context": "Question: S1413 repeats the done slice S1564. What should happen to it?\nOptions:\n1. Retire as duplicate: close S1413 with a note that S1564 (adj 1096) delivered the fix. The draft above becomes unnecessary.\n2. Verify only: keep the spec above, which runs the existing tests and changes no code.\n3. Widen: also allow the quoted command verbatim. This reverses adj 1096, which decided \"drop\".\nRecommend: 1 - S1564 is done and covers the S1400 evidence, so the slice has no work left.\nDecision key: perm.quoted-check-command-2\nadj check perm.quoted-check-command: decided as adj 1096; proposed key perm.quoted-check-command-2.",
  "decision": "Retire S1413 as duplicate of done S1564 (adj 1096).",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1413"
  ],
  "history": [
    {
      "date": "2026-12-21",
      "event": "ask"
    },
    {
      "date": "2026-12-21",
      "event": "decide"
    }
  ]
}
---
