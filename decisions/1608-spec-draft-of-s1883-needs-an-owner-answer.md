---
{
  "id": 1608,
  "title": "Spec draft of S1883 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1883-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: Close S1883 as a duplicate of S1847?\nRoutine: yes\nS1847 is open and specced. It denies an ungranted `rg` call with a reason that names the Grep tool, which covers the multi-path command S1883 reports. Its reach on cloud roles is still open as adj 1598.\nOptions:\n1. close-duplicate: S1883 ships nothing and is closed, and S1847 carries the fix\n2. add-case: keep S1883 until S1847 lands, then add the reported quoted-pipe, multiple-absolute-path command as one more case in S1847's test\nRecommend: 1 - the added case would take the same path through the rule as S1847's cases, so it repeats a check (adj 1116)\nDecision key: slices.s1883-duplicate",
  "decision": "slices.s1883-duplicate: 1 - close-duplicate",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1883 needs an owner answer",
  "refs": [
    "S1883"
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
