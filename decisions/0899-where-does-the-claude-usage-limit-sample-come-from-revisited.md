---
{
  "id": 899,
  "title": "Where does the Claude usage-limit sample come from? (revisited)",
  "status": "superseded",
  "key": "vendor.claude-usage-limit",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-03",
  "decided_at": "2026-12-03",
  "context": "S780: the candidate from adj 795 was never promoted; agents may not read ~/.local/state/ork/fixtures/.",
  "options": [
    {
      "label": "promote-candidate",
      "summary": "Jon promotes the saved candidate into testdata"
    },
    {
      "label": "capture-in-slice",
      "summary": "the implementer captures a sample from a run record or a fresh limit hit"
    }
  ],
  "recommendation": {
    "label": "promote-candidate",
    "reasoning": "As adj 795"
  },
  "decision": "capture-in-slice",
  "rationale": "Jon answered an interactive question, session 1783f04d, 2026-12-03: chose 'Capture in slice' for S780, superseding adj 795 promote-candidate",
  "supersedes": [
    795
  ],
  "superseded_by": 900,
  "refs": [
    "S780"
  ],
  "history": [
    {
      "date": "2026-12-03",
      "event": "ask"
    },
    {
      "date": "2026-12-03",
      "event": "decide"
    },
    {
      "date": "2026-12-03",
      "event": "supersede",
      "note": "supersedes 795"
    },
    {
      "date": "2026-12-03",
      "event": "supersede",
      "note": "by 900"
    }
  ]
}
---
