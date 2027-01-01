---
{
  "id": 1602,
  "title": "Spec draft of S1869 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1869-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: How should ork check a report parser against its role prompt's report shape?\nRoutine: yes\nOptions:\n1. code-test: a Go test builds reports from the prompts' own labels and examples, runs the parsers on them, and the slice fixes the gaps it finds; a brand new parser still needs its own row\n2. prompt-sentence: the spec draft and spec check prompts ask for a test case in the prompt's shape whenever a slice parses a report part; it covers new parsers but relies on a model and fixes nothing today\n3. both: the test and parser fixes, plus the prompt sentence; widest cover, with prompt and golden changes on top\nRecommend: 1 - it is deterministic, needs no prompt change and catches the two gaps that exist now\nDecision key: report.parser-shape-check",
  "decision": "report.parser-shape-check: 1 - code-test",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1869 needs an owner answer",
  "refs": [
    "S1869"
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
