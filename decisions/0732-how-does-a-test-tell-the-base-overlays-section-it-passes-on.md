---
{
  "id": 732,
  "title": "How does a test tell the Base overlays section it passes on base by design?",
  "status": "decided",
  "key": "base-overlays.guard-test-marker",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S682: mark a new test that passes on base by design (a guard) in Base overlays.",
  "options": [
    {
      "label": "doc-comment",
      "summary": "a fixed // ork:passes-on-base line in the test's doc comment, read with go/ast"
    },
    {
      "label": "spec-tag",
      "summary": "a (passes on base) tag in Failing tests"
    },
    {
      "label": "prompt-only",
      "summary": "the implementer says so in its handoff"
    }
  ],
  "recommendation": {
    "label": "doc-comment",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "doc-comment",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S682"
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
