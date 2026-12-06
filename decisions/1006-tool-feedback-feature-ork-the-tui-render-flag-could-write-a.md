---
{
  "id": 1006,
  "title": "Tool feedback (feature, ork): the TUI render flag could write a WxH render where a rebuild notice gets cut, so the colon",
  "status": "decided",
  "key": "tool-feedback.ork-1a25f8b0",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, wave-tick standing instruction, 2026-12-05 ~22:15 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "Proposal: the TUI render flag could write a WxH render where a rebuild notice gets cut, so the colon fallback shows up without guessing a size\nRole: ui\nRun: ork-20261206-023621-ad226f2a\nProject: ork\nItem: S1400\nEvidence: rebuild-released at 60x12 showed only \"rebuild pending | 4 projects\"; I picked 60x12 by hand to find it",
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
  "rationale": "Routine tool-feedback ask; Jon's wave-tick instruction: 'take the recommendation on routine owner questions'.",
  "refs": [
    "S1400"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    },
    {
      "date": "2026-12-05",
      "event": "decide"
    }
  ]
}
---
