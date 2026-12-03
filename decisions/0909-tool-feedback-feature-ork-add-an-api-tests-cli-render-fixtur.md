---
{
  "id": 909,
  "title": "Tool feedback (feature, ork): add an `api-tests` CLI render fixture so diagnostic lines of ork api tests can be rendered",
  "status": "decided",
  "key": "tool-feedback.ork-8c3ed46c",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-03",
  "decided_at": "2026-12-03",
  "context": "Proposal: add an `api-tests` CLI render fixture so diagnostic lines of ork api tests can be rendered rather than written by hand from test expectations\nRole: ui\nRun: ork-20261203-184114-e33a279e\nProject: ork\nItem: S938\nEvidence: S938 brief says no fixture prints the four new strings; the api fixture render (api.txt) shows only outline, sym, files and spec",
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
  "rationale": "Standing delegation (session 1783f04d, 2026-12-03): take the recommendation on routine owner questions. Filed as S1011.",
  "refs": [
    "S938"
  ],
  "history": [
    {
      "date": "2026-12-03",
      "event": "ask"
    },
    {
      "date": "2026-12-03",
      "event": "decide"
    }
  ]
}
---
