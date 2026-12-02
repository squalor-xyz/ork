---
{
  "id": 865,
  "title": "How does ork wait --wake separate its two wake blocks from the wait's own lines?",
  "status": "decided",
  "key": "cli.wait-wake-blocks",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "S822: renders/wait-wake.txt runs the before tick, the wait line and the after tick together.",
  "options": [
    {
      "label": "blank-lines",
      "summary": "One blank line after the before tick and one before the after tick, in text mode only; --json unchanged"
    },
    {
      "label": "headers",
      "summary": "Label the ticks 'wake p (before)' and 'wake p (after)'"
    }
  ],
  "recommendation": {
    "label": "blank-lines",
    "reasoning": "The UI pass on S803 found the wait line hard to find between two ticks; blank lines are how other multi-block ork texts separate blocks and cost no columns."
  },
  "decision": "blank-lines",
  "rationale": "Standing delegation 2026-11-29 (\"just go with your best suggestions\"); routine call while speccing S822, 2026-12-02",
  "refs": [
    "S822"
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
