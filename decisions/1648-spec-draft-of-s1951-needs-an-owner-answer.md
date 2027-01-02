---
{
  "id": 1648,
  "title": "Spec draft of S1951 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1951-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: How should an owner's \"allow it\" answer reach the implementer's sandbox?\nThis adds a second way to widen one run's allow list, so it is yours to decide. The draft follows option 1.\nOptions:\n1. answer-allow: `ork answer RUN TEXT --allow PATTERN` grants the pattern to the run as `retry --allow` does (CLI only), and the resumed brief says the text grants nothing\n2. record-only: no new grant; the resumed brief says the text grants nothing and the command must run as a `Test run:` Check row or outside the sandbox\nRecommend: 1 - it makes the decision take effect with an explicit grant, like `--read` (adj 1274), and still records the commands that stay denied.\nDecision key: launch.answer-allow",
  "refs": [
    "S1951"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
