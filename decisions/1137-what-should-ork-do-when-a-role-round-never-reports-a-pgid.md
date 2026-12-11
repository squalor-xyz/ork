---
{
  "id": 1137,
  "title": "What should ork do when a role round never reports a PGID?",
  "status": "decided",
  "key": "runs.no-pgid",
  "decided_by": "Jon Robbins",
  "created": "2026-12-10",
  "decided_at": "2026-12-11",
  "options": [
    {
      "label": "a",
      "summary": "treat no PGID within 2m of Runner.Run as died; rerun once then pause"
    },
    {
      "label": "b",
      "summary": "won't fix; a failed Start already errors at once"
    },
    {
      "label": "c",
      "summary": "configurable start deadline"
    }
  ],
  "recommendation": {
    "label": "a"
  },
  "decision": "a",
  "rationale": "Jon chose option a (Dead after 2m) in AskUserQuestion, wave session 2026-12-11",
  "refs": [
    "S1746"
  ],
  "history": [
    {
      "date": "2026-12-10",
      "event": "ask"
    },
    {
      "date": "2026-12-11",
      "event": "decide"
    }
  ]
}
---
