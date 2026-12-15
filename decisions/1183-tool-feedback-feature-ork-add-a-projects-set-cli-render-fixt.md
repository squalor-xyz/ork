---
{
  "id": 1183,
  "title": "Tool feedback (feature, ork): add a projects-set CLI render fixture that runs the new field flags so the result line of ",
  "status": "decided",
  "key": "tool-feedback.ork-2f00c92d",
  "decided_by": "Jon",
  "created": "2026-12-14",
  "decided_at": "2026-12-14",
  "context": "Proposal: add a projects-set CLI render fixture that runs the new field flags so the result line of each new flag is on the approval card\nRole: ui\nRun: ork-20261214-050448-4afdecee\nProject: ork\nItem: S1898\nEvidence: projects-set.txt runs only --push/--bell/--cap/--ui-doc/--preset/--allow/--env-line/--ref-bundle/--unset-vendor-env; the spec_ahead_buffer= result line is only checked in cli_test.go:2125",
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
    "S1898"
  ],
  "history": [
    {
      "date": "2026-12-14",
      "event": "ask"
    },
    {
      "date": "2026-12-14",
      "event": "decide"
    }
  ]
}
---
