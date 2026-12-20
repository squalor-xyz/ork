---
{
  "id": 1347,
  "title": "Which other slicer calls that pass the worktree root move to the check folder?",
  "status": "decided",
  "key": "engine.slicer-root-scope",
  "decided_by": "Jon",
  "via": "orchestrator delegate, 2026-12-20 chat",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Raised by ork spec draft S2076 on 2026-12-20.",
  "options": [
    {
      "label": "named",
      "summary": "Named calls only: runChecks Check and Render, the S1812 render, finishInOrk and land.go"
    },
    {
      "label": "all-reads-writes",
      "summary": "Also every other ShowRaw/Show/List/Note/Done/Handoff/Config call passing rec.Worktree (~40 calls)"
    },
    {
      "label": "named-plus-writes",
      "summary": "Named calls plus the finishInOrk writes (NoteBy, Done, Handoff)"
    }
  ],
  "recommendation": {
    "label": "named"
  },
  "decision": "named",
  "rationale": "Routine call under Jon's standing delegation (2026-12-19: answer myself, take the recommendation): matches the slice text and decided adj 1330.",
  "refs": [
    "S2076"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    }
  ]
}
---
