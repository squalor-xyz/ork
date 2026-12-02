---
{
  "id": 868,
  "title": "How does the implementer learn, before handoff, that its own added proposed line cites a decided record (S781)?",
  "status": "decided",
  "key": "review.proposed-decided-implementer",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "S781, speccing 2026-12-02. S754 (run ork-20261130-172408-0df23cfe) wrote proposed next to adj 790, decided before the run; only the reviewer brief flagged it.",
  "options": [
    {
      "label": "cited-reminder",
      "summary": "When the implementer's Cited decisions section lists a decided record, add one line telling it not to mark text citing that record as proposed; the reviewer check stays as it is"
    },
    {
      "label": "pre-review-round",
      "summary": "Resume the implementer once before the reviewer when the check fires on its own new lines (adj 721 chose against a pre-review round)"
    },
    {
      "label": "api-self-check",
      "summary": "Add an ork api command that runs the diff checks, and tell the implementer to run it before finishing"
    }
  ],
  "recommendation": {
    "label": "cited-reminder",
    "reasoning": "Lines the implementer adds in a round are not in that round's diff-based sections, so only the brief can warn it in time. The decided status is already in its Cited decisions section (S684); one line uses it at no cost and stays inside adj 721 (implementer-brief, no extra round)."
  },
  "decision": "cited-reminder",
  "rationale": "Standing delegation 2026-11-29 ('just go with your best suggestions'); routine call while speccing S781, 2026-12-02",
  "refs": [
    "S781"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    }
  ]
}
---
