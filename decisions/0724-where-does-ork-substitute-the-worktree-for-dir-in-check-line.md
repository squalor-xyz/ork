---
{
  "id": 724,
  "title": "Where does ork substitute the worktree for DIR in Check lines?",
  "status": "decided",
  "key": "checks.dir-placeholder",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "A spec's DIR placeholder fails a round when ork runs the Check line as written.",
  "options": [
    {
      "label": "rows",
      "summary": "replace DIR only in the rows sliceChecks builds"
    },
    {
      "label": "rows-and-briefs",
      "summary": "also in checkCommandSections and the implementer brief"
    },
    {
      "label": "everywhere",
      "summary": "also in the spec check and plan warnings"
    }
  ],
  "recommendation": {
    "label": "rows",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "rows",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S666"
  ],
  "history": [
    {
      "date": "2026-11-29",
      "event": "ask"
    },
    {
      "date": "2026-11-29",
      "event": "decide"
    }
  ]
}
---
