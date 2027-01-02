---
{
  "id": 1657,
  "title": "Spec draft of S1965 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1965-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: How should ork recognise a slice that only awaits a hand retirement?\nRoutine: yes\nslicer already has the `needs-owner` hold flag (this project's `hold_flags`). The spec-ahead pick skips held slices, but the spec check does not look at the flag.\nOptions:\n1. Spec text: the spec check holds a slice whose first Implement step begins \"Start no run\", with a finding and no role run.\n2. Hold flag: the spec check holds a slice flagged needs-owner, and someone must set that flag on each such slice.\n3. Both: hold on either the \"Start no run\" first step or the needs-owner flag.\nRecommend: 1 - it covers the reported case with no extra tracking step and matches the slice title.\nDecision key: checks.start-no-run",
  "decision": "checks.start-no-run: 1 - Spec text",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1965 needs an owner answer",
  "refs": [
    "S1965"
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
