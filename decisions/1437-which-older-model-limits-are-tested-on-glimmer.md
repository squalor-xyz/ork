---
{
  "id": 1437,
  "title": "Which older-model limits are tested on Glimmer?",
  "status": "decided",
  "key": "roles.local-limit-tests",
  "asked_by": "Claude (orchestrator)",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "AskUserQuestion, ork orchestrator session 2026-12-28",
  "created": "2026-12-28",
  "decided_at": "2026-12-28",
  "context": "Results go to Jon before any limit changes. Local models still do not review (rule u14).",
  "options": [
    {
      "label": "test-session",
      "summary": "Replay landed slices with different fresh-session limits, local model only"
    },
    {
      "label": "also-reviews",
      "summary": "Also compare local reviews with cloud reviews"
    },
    {
      "label": "leave",
      "summary": "Leave the limits alone"
    }
  ],
  "recommendation": {
    "label": "test-session",
    "reasoning": "The 70K fresh-session limit (adj 335) and 90K ceiling (adj 961) were not measured on Glimmer."
  },
  "decision": "test-session",
  "rationale": "Jon 2026-12-28 chose 'Test session limit (Recommended)'. Earlier the same day: '(I think a lot of the rules were based around the old models not working right)'.",
  "history": [
    {
      "date": "2026-12-28",
      "event": "ask"
    },
    {
      "date": "2026-12-28",
      "event": "decide"
    }
  ]
}
---
