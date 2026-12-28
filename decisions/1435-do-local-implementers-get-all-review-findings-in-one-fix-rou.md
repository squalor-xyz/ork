---
{
  "id": 1435,
  "title": "Do local implementers get all review findings in one fix round?",
  "status": "decided",
  "key": "roles.local-fix-rounds-all",
  "asked_by": "Claude (orchestrator)",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "AskUserQuestion, ork orchestrator session 2026-12-28",
  "created": "2026-12-28",
  "decided_at": "2026-12-28",
  "context": "Replaces adj 1085 and adj 1088. The reviewer still reviews the whole diff after such a round, so adj 1098 stays.",
  "options": [
    {
      "label": "all-findings",
      "summary": "Send every fix finding in one round, as cloud models get"
    },
    {
      "label": "one-plus-docs",
      "summary": "One code or test finding plus every documentation fix"
    },
    {
      "label": "one-per-round",
      "summary": "Keep adj 1085"
    }
  ],
  "recommendation": {
    "label": "all-findings",
    "reasoning": "adj 1085 was made for an older local model with a small context. One per round cost S2174 a round and helped S1475 reach its round limit."
  },
  "decision": "all-findings",
  "rationale": "Jon 2026-12-28 chose 'Send all findings (Recommended)'. Earlier the same day: '(I think a lot of the rules were based around the old models not working right)'.",
  "supersedes": [
    1085,
    1088
  ],
  "history": [
    {
      "date": "2026-12-28",
      "event": "ask"
    },
    {
      "date": "2026-12-28",
      "event": "decide"
    },
    {
      "date": "2026-12-28",
      "event": "supersede",
      "note": "supersedes 1085"
    },
    {
      "date": "2026-12-28",
      "event": "supersede",
      "note": "supersedes 1088"
    }
  ]
}
---
