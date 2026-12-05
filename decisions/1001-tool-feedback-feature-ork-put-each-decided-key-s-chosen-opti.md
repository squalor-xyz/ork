---
{
  "id": 1001,
  "title": "Tool feedback (feature, ork): put each decided key's chosen option in the brief's Cited decisions lines, not only its st",
  "status": "decided",
  "key": "tool-feedback.ork-37a5b567",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, wave-tick standing instruction, 2026-12-05 ~16:55 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "Proposal: put each decided key's chosen option in the brief's Cited decisions lines, not only its status\nRole: spec-check\nSpec check: S1371\nProject: ork\nItem: S1371\nEvidence: the S1371 spec depends on which option adj 999 chose, but the brief said only \"decided\". The brief forbids running adj check on a listed key, so I ran one read-only `adj check roles.local-edit-tab-fix --root /home/jon/code/squalor-xyz/ork` anyway to get \"Decision: corrective-deny\". I am stating that departure from the brief here.",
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
    "S1371"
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
