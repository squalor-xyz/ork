---
{
  "id": 1319,
  "title": "What does publish do when the target checkout is dirty, off main or has no upstream?",
  "status": "decided",
  "key": "feedback.publish-blocked",
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "interactive question, Claude Code session, 2026-12-17",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "Open spec question of S2098, under adj 1315 (feedback.staging).",
  "options": [
    {
      "label": "stop-staged",
      "summary": "nothing is written to the repo, the item stays staged and ork shows the reason; a project with no upstream cannot publish"
    },
    {
      "label": "allow-no-upstream",
      "summary": "dirty or off main stops it; with no upstream ork commits locally without pushing"
    },
    {
      "label": "temp-worktree",
      "summary": "publish from a clean worktree of origin/main"
    }
  ],
  "recommendation": {
    "label": "stop-staged"
  },
  "decision": "stop-staged",
  "rationale": "Jon chose 'Stop, keep staged (Recommended)' in an interactive question on 2026-12-17.",
  "refs": [
    "S2098"
  ],
  "history": [
    {
      "date": "2026-12-17",
      "event": "ask"
    },
    {
      "date": "2026-12-17",
      "event": "decide"
    }
  ]
}
---
