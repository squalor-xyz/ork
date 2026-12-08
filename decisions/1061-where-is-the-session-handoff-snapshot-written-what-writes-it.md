---
{
  "id": 1061,
  "title": "Where is the session handoff snapshot written, what writes it, and what does it hold?",
  "status": "decided",
  "key": "state.session-handoff",
  "asked_by": "Claude",
  "decided_by": "Jon",
  "recorded_by": "Claude",
  "via": "ork wave session 2026-12-08 AskUserQuestion",
  "created": "2026-12-08",
  "decided_at": "2026-12-08",
  "context": "Jon asked 2026-12-08 for a code-written handoff so a crash, reset or clear loses no progress. Also decided: trigger is ork handoff save from the tick and from the daemon on every run state change; content is machine JSON plus rendered markdown, with ork handoff resume to print it.",
  "options": [
    {
      "label": "state-dir-plus-scratch",
      "summary": "Written to ~/.local/state/ork/handoff/ with a copy at .scratch/handoff-latest.md"
    },
    {
      "label": "scratch-only",
      "summary": "Only .scratch/"
    },
    {
      "label": "committed",
      "summary": "Committed to the repo"
    }
  ],
  "recommendation": {
    "label": "state-dir-plus-scratch"
  },
  "decision": "state-dir-plus-scratch",
  "rationale": "Jon chose the recommendations: state dir plus .scratch copy; ork handoff save from the tick and the daemon on every run state change; JSON plus rendered markdown.",
  "history": [
    {
      "date": "2026-12-08",
      "event": "ask"
    },
    {
      "date": "2026-12-08",
      "event": "decide"
    }
  ]
}
---
