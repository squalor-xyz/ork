---
{
  "id": 1324,
  "title": "What do later findings, new slices and carve slivers do when publishing is blocked?",
  "status": "decided",
  "key": "filing.publish-blocked",
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "interactive question, Claude Code session, 2026-12-17",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "Open spec question of S2100, under adj 1315 (feedback.staging).",
  "options": [
    {
      "label": "no-file",
      "summary": "take no slice ID and show the error, for the owner or the run to retry; a later finding stays open in its run record"
    },
    {
      "label": "file-anyway",
      "summary": "file without publishing, as adj 1110 says"
    },
    {
      "label": "stage",
      "summary": "wait in ork's staging area and are retried"
    }
  ],
  "recommendation": {
    "label": "no-file"
  },
  "decision": "no-file",
  "rationale": "Jon chose 'Don't file, show error (Recommended)' in an interactive question on 2026-12-17.",
  "supersedes": [
    1110
  ],
  "refs": [
    "S2100"
  ],
  "history": [
    {
      "date": "2026-12-17",
      "event": "ask"
    },
    {
      "date": "2026-12-17",
      "event": "decide"
    },
    {
      "date": "2026-12-17",
      "event": "supersede",
      "note": "supersedes 1110"
    }
  ]
}
---
