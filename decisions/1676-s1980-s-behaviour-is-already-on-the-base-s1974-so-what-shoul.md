---
{
  "id": 1676,
  "title": "S1980's behaviour is already on the base (S1974), so what should happen to the slice?",
  "status": "open",
  "key": "autopilot.s1980-q1",
  "created": "2027-01-02",
  "context": "Question: S1980's behaviour is already on the base (S1974), so what should happen to the slice?\nOptions:\n1. drop: close S1980 as already covered by S1974, with no code, test or docs change\n2. tests only: add the block, trailing, comment-and-code and slashes-in-a-string rows to `TestTemplateTestFindings`, expected to pass on the base, with no code, docs or changelog change\nRecommend: 1 - the \"comment only\" row already guards this, and the parser does not treat comments as string literals",
  "options": [
    {
      "label": "drop",
      "summary": "close S1980 as already covered by S1974, with no code, test or docs change"
    },
    {
      "label": "tests only",
      "summary": "add the block, trailing, comment-and-code and slashes-in-a-string rows to `TestTemplateTestFindings`, expected to pass on the base, with no code, docs or changelog change"
    }
  ],
  "recommendation": {
    "label": "drop",
    "reasoning": "the \"comment only\" row already guards this, and the parser does not treat comments as string literals"
  },
  "refs": [
    "S1980"
  ],
  "history": [
    {
      "date": "2027-01-02",
      "event": "ask"
    }
  ]
}
---
