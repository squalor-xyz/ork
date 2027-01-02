---
{
  "id": 1653,
  "title": "Spec draft of S1958 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1958-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: How should ork handle an owner answer that depends on a query the role may not run?\nOptions:\n1. brief-note: the brief says the answer approves no command, and the role asks the owner for the value; no allowlist changes.\n2. grant-from-answer: the owner names a read-only command with the answer, and ork adds it to that run's allowed forms; this needs a new input and widens the allowlist.\nRecommend: 1 - it fixes the silent dead end without widening what any role may run, and it does not require ork to guess a command from free text.\nDecision key: brief.answer-command",
  "refs": [
    "S1958"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
