---
{
  "id": 1137,
  "title": "What should ork do when a role round never reports a PGID?",
  "status": "open",
  "key": "runs.no-pgid",
  "created": "2026-12-10",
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
  "refs": [
    "S1746"
  ],
  "history": [
    {
      "date": "2026-12-10",
      "event": "ask"
    }
  ]
}
---
