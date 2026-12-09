---
{
  "id": 850,
  "title": "Should the 2026-12-01 error exit with no log be in S780?",
  "status": "decided",
  "key": "vendor.error-exit-log",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "S780 spec draft, 2026-12-01.",
  "options": [
    {
      "label": "settled-scope",
      "summary": "Settled scope: this slice classifies the usage limit as out of credits and names the first line of any other unclassified Claude result. An error exit and a missing attempt log stay as they are."
    },
    {
      "label": "name-the-error",
      "summary": "Name the error: an error exit appends the runner error to the stop line, and no new log is kept."
    },
    {
      "label": "keep-the-attempt-log",
      "summary": "Keep the attempt log: also save that attempt's stdout and stderr in the run directory and list the name from ork show."
    }
  ],
  "recommendation": {
    "label": "settled-scope",
    "reasoning": "adj 794 and adj 795 already decide this slice, and where a failed attempt's log lives is a separate retention choice."
  },
  "decision": "settled-scope",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation (scoping question, S780 spec draft, 2026-12-01).",
  "refs": [
    "S780"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    },
    {
      "date": "2026-12-01",
      "event": "decide"
    }
  ]
}
---
