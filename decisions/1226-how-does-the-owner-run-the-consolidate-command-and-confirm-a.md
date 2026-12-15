---
{
  "id": 1226,
  "title": "How does the owner run the consolidate command and confirm a group?",
  "status": "decided",
  "key": "feedback.consolidate-confirm",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: How does the owner run the consolidate command and confirm a group?\nOptions:\n1. apply-flag: `ork feedback consolidate P` prints the groups, and `--apply KEEPER` confirms one group\n2. adj-question: the command files one adj question per group, and ork retires the duplicates once it is decided\n3. prompt: the command asks yes or no for each group in the terminal\nRecommend: 1 - it keeps no state, writes nothing until asked, and an orchestrator can run it without a terminal prompt\nDecision key: feedback.consolidate-confirm",
  "decision": "apply-flag: `ork feedback consolidate P` prints the groups, and `--apply KEEPER` confirms one group",
  "rationale": "Answered in ork on 2026-12-15: How does the owner run the consolidate command and confirm a group? (S1823)",
  "refs": [
    "S1823"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    },
    {
      "date": "2026-12-15",
      "event": "decide"
    }
  ]
}
---
