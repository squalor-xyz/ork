---
{
  "id": 910,
  "title": "Tool feedback (feature, ork): In the Base overlays section, mark which new tests are expected to pass on the base (prese",
  "status": "decided",
  "key": "tool-feedback.ork-c2fe7472",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-03",
  "decided_at": "2026-12-03",
  "context": "Proposal: In the Base overlays section, mark which new tests are expected to pass on the base (preserve-behavior tests) so the reviewer can skip re-running them\nRole: reviewer\nRun: ork-20261203-184120-8fb56a25\nProject: ork\nItem: S937\nEvidence: Holds tests and negative Rules cases pass under overlay-1-api.json by design, as the implementer also noted",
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
  "rationale": "Standing delegation (session 1783f04d, 2026-12-03): take the recommendation on routine owner questions. Already filed as S1010 (same proposal); evidence added there as a note.",
  "refs": [
    "S937"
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
