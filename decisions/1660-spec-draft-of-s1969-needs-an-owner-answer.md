---
{
  "id": 1660,
  "title": "Spec draft of S1969 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1969-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: Should the spec check also get read-only git check-ignore?\n`adj context` is already allowed (S2176). The open item is the repeat report on this slice that `git check-ignore` is denied to the spec check. Option 3 or 4 would replace the drafted sections.\nOptions:\n1. spec-check-only: add the reviewer and gate's two check-ignore entries to the spec check, including the carve.\n2. both-spec-roles: add them to the spec check and the spec draft.\n3. say-denied: add no grant; the spec check prompt says check-ignore is denied and to use git ls-files.\n4. close-done: add no grant and no prompt text; close the slice as covered by S2176.\nRecommend: 1 - it matches the reported denial, and the command writes nothing.\nDecision key: launch.spec-check-git-check-ignore",
  "refs": [
    "S1969"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
