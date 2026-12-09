---
{
  "id": 409,
  "title": "How do docs/guide.md and docs/design.md cite code?",
  "status": "decided",
  "key": "docs.citation-form",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "claude",
  "via": "interactive question, session 2f4ee55a, 2026-11-17",
  "created": "2026-11-17",
  "decided_at": "2026-11-17",
  "context": "Review 2026-11-12 F6: path:line citations go stale each slice; Doc accuracy is 33 of 79 reviewer fix findings and the test only checks the line exists.",
  "options": [
    {
      "label": "a",
      "summary": "path and symbol with no line number, checked by a test"
    },
    {
      "label": "b",
      "summary": "keep the line and add the symbol; the test checks the symbol is inside the range"
    },
    {
      "label": "c",
      "summary": "no change"
    }
  ],
  "recommendation": {
    "label": "a",
    "reasoning": "A symbol survives edits that move lines, and a test can check it."
  },
  "decision": "a",
  "rationale": "Owner chose 'Path and symbol (Recommended)' in an interactive question on 2026-11-17 (session 2f4ee55a).",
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
