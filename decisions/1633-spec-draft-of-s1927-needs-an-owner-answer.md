---
{
  "id": 1633,
  "title": "Spec draft of S1927 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1927-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: Which added regexps does ork treat as source-scanning and run against the worktree?\nRoutine: yes\nOptions:\n1. Reads in function: a regexp used by a function in the same file that also calls os.ReadFile, os.Open or os.OpenFile. This catches the S1636 case with little noise, but misses source passed in through a helper.\n2. Reads in file: any added regexp in a Go file that calls one of those functions anywhere. This catches more, and also lists regexps that only parse slice or prompt text.\n3. Every regexp: any added or changed literal regexp in a non-test Go file. This misses nothing, but broad patterns such as list markers fill the brief with matches.\nRecommend: 1 - it covers the reported case and keeps the section short enough to be read.\nDecision key: brief.source-regex-selection",
  "decision": "brief.source-regex-selection: 1 - Reads in function",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1927 needs an owner answer",
  "refs": [
    "S1927"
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
