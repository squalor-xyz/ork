---
{
  "id": 1022,
  "title": "Tool feedback (feature, ork): when a parity scenario has an empty fixture, flag the code paths that only run inside a Gi",
  "status": "decided",
  "key": "tool-feedback.ork-cd5882a4",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, wave-tick standing instruction, 2026-12-06 ~09:40 ET",
  "created": "2026-12-06",
  "decided_at": "2026-12-06",
  "context": "Proposal: when a parity scenario has an empty fixture, flag the code paths that only run inside a Git repo, since parity will not compare them\nRole: reviewer\nRun: ork-20261206-141944-5bb9ec62\nProject: slicer-go\nItem: S22\nEvidence: remove.json fixture {} skips vcs.Subjects and the retire staging hint",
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
  "history": [
    {
      "date": "2026-12-06",
      "event": "ask"
    },
    {
      "date": "2026-12-06",
      "event": "decide"
    }
  ]
}
---
