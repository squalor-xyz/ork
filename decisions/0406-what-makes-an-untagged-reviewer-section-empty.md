---
{
  "id": 406,
  "title": "What makes an untagged reviewer section empty?",
  "status": "decided",
  "key": "review.nothing-section",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "claude",
  "via": "interactive question, session 2f4ee55a, 2026-11-17",
  "created": "2026-11-17",
  "decided_at": "2026-11-17",
  "context": "Review 2026-11-12 F2: a section that says nothing and then explains what was traced counts as a fix finding, so 29 of 65 landed runs ran a fix round with no [fix] tag.",
  "options": [
    {
      "label": "a",
      "summary": "its first line says nothing or none; later prose is evidence, not a finding; an untagged finding is still a fix finding"
    },
    {
      "label": "b",
      "summary": "only tagged findings count in every section; other untagged prose is a shape error"
    },
    {
      "label": "c",
      "summary": "no change"
    }
  ],
  "recommendation": {
    "label": "a",
    "reasoning": "Matches what reviewers write and keeps the untagged-is-fix rule for real findings."
  },
  "decision": "a",
  "rationale": "Owner chose 'First line says nothing (Recommended)' in an interactive question on 2026-11-17 (session 2f4ee55a).",
  "refs": [
    "docs/review-2026-11-12-workflow.md"
  ],
  "history": [
    {
      "date": "2026-11-17",
      "event": "ask"
    },
    {
      "date": "2026-11-17",
      "event": "decide"
    }
  ]
}
---
