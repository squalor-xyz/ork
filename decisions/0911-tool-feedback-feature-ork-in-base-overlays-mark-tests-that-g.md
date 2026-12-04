---
{
  "id": 911,
  "title": "Tool feedback (feature, ork): In Base overlays, mark tests that guard against a regression the slice itself could add, s",
  "status": "decided",
  "key": "tool-feedback.ork-dd06273b",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-03",
  "decided_at": "2026-12-03",
  "context": "Proposal: In Base overlays, mark tests that guard against a regression the slice itself could add, since they pass with the base bodies by design\nRole: gate\nRun: ork-20261203-184120-8fb56a25\nProject: ork\nItem: S937\nEvidence: TestResolveFilesEmptyHeadingAnchors passes under overlay-1-api.json because the empty-heading bug came with this slice's new code",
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
