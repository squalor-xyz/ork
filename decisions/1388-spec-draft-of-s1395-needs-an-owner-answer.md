---
{
  "id": 1388,
  "title": "Spec draft of S1395 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1395-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-21",
  "created": "2026-12-21",
  "decided_at": "2026-12-21",
  "context": "Question: How does a spec name the edited branch for the check?\nOptions:\n1. Edited symbols line: a marker line `Edited symbols:` with backticked function names in Implement, matching `Deleted symbols:`. The check lists existing test lines that call them.\n2. Trigger on the phrase: the check fires on the words \"No other existing test changes\" and takes the function names from the Files-listed .go files. This needs no new marker, but it lists more tests and is less precise.\n3. Prompt only: the spec-draft prompt requires the draft to list the rows by hand, with no code check.\nRecommend: 1 - it is deterministic, reuses the `Deleted symbols:` machinery, and lists only the tests that call the named function.\nDecision key: speccheck.edited-branch-marker",
  "decision": "1 Edited symbols marker line in Implement, matching Deleted symbols",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1395"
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
