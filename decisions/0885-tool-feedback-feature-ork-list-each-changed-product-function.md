---
{
  "id": 885,
  "title": "Tool feedback (feature, ork): list each changed product function's direct callers on the wire path (for example the CLI ",
  "status": "decided",
  "key": "tool-feedback.ork-56d29bef",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "Proposal: list each changed product function's direct callers on the wire path (for example the CLI fail printer) in ork api changed, so a reviewer can trace how an error is shown without several sym lookups\nRole: reviewer\nRun: ork-20261203-005811-7aaff466\nProject: ork\nItem: S767\nEvidence: tracing feedbackFileError to the CLI output took four ork api sym calls (call, callRewriting, failErrWith, fail)",
  "options": [
    {
      "label": "file",
      "summary": "ork files it as a slice in ork"
    },
    {
      "label": "drop",
      "summary": "not acted on"
    }
  ],
  "recommendation": {
    "label": "file",
    "reasoning": "A role proposed it; code cannot judge its cost."
  },
  "decision": "drop",
  "rationale": "Owner answer in the wave session 2026-12-02 (AskUserQuestion): file 872, drop 877 and 885",
  "refs": [
    "S767"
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
