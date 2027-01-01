---
{
  "id": 1577,
  "title": "Spec draft of S1838 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1838-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: S1828 already names the changed line but cuts the quote before entry.Vendor; how should S1838 close the gap?\nRoutine: yes\nS1838 has the same evidence as the finished S1828, and the adj 1140 rationale says it was filed as S1828. The gap left is the 80-rune cut of the quoted line.\nOptions:\n1. Longer quote: quote the one changed line up to 200 runes, a small change in one file and its test.\n2. Name arguments: parse the base and worktree files and name only the changed call arguments, which is more precise but needs new matching logic.\n3. Retire: close S1838 as a duplicate of S1828 and accept the 80-rune cut.\nRecommend: 1 - it shows `entry.Vendor` in the reported case with very little new code.\nDecision key: unreached.changed-argument",
  "decision": "unreached.changed-argument: 1 - Longer quote",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1838 needs an owner answer",
  "refs": [
    "S1838"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    },
    {
      "date": "2027-01-01",
      "event": "decide"
    }
  ]
}
---
