---
{
  "id": 795,
  "title": "Where does the Claude usage-limit sample come from?",
  "status": "superseded",
  "key": "vendor.claude-usage-limit",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S780: S753/S754 usage-limit exits on 2026-11-30 ended unclassified. Decision 77 wants a real sample the owner marks; ork saved a Claude candidate of that round under ~/.local/state/ork/fixtures/, which agents may not read. Left open for Jon.",
  "options": [
    {
      "label": "promote-candidate",
      "summary": "Jon promotes the saved candidate into testdata/vendors/claude/07-usage-limit.* (redacted, adj 78) before the slice starts"
    },
    {
      "label": "capture-in-slice",
      "summary": "the implementer captures a sample from a run record or a fresh limit hit"
    },
    {
      "label": "other-signal",
      "summary": "match a non-text signal such as a rejected rate_limit_event"
    }
  ],
  "recommendation": {
    "label": "promote-candidate",
    "reasoning": "Decision 77 asks for a real owner-marked sample; the draft has not seen the exact sentence and does not guess one."
  },
  "decision": "promote-candidate",
  "rationale": "Jon answered an interactive question, session 8d711f67, 2026-12-01: chose 'promote-candidate (Recommended)'.",
  "superseded_by": 899,
  "refs": [
    "S780"
  ],
  "history": [
    {
      "date": "2026-11-30",
      "event": "ask"
    },
    {
      "date": "2026-11-30",
      "event": "decide"
    },
    {
      "date": "2026-12-03",
      "event": "supersede",
      "note": "by 899"
    }
  ]
}
---
