---
{
  "id": 1165,
  "title": "Tool feedback (feature, ork): add an api-refs-guards CLI render fixture so a refs output change can be rendered without ",
  "status": "decided",
  "key": "tool-feedback.ork-0f825308",
  "decided_by": "Jon",
  "created": "2026-12-12",
  "decided_at": "2026-12-14",
  "context": "Proposal: add an api-refs-guards CLI render fixture so a refs output change can be rendered without hand-writing it from test strings\nRole: ui\nRun: ork-20261212-235143-47276fdc\nProject: ork\nItem: S1825\nEvidence: none of the 4 fixtures named for internal/cli/api.go prints refs output, so refs-guards-80x24.txt was hand-copied from refsguards_test.go:29",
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
  "decision": "file",
  "rationale": "Owner answer 2026-12-14 (session, AskUserQuestion): Jon chose 'File as slices' for the open ork tool-feedback asks",
  "refs": [
    "S1825"
  ],
  "history": [
    {
      "date": "2026-12-12",
      "event": "ask"
    },
    {
      "date": "2026-12-14",
      "event": "decide"
    }
  ]
}
---
