---
{
  "id": 1139,
  "title": "Which project does the ork ai hook SessionStart tick report (S1760)?",
  "status": "decided",
  "key": "tick.hook-project",
  "asked_by": "Jon Robbins",
  "decided_by": "Jon Robbins",
  "created": "2026-12-11",
  "decided_at": "2026-12-11",
  "options": [
    {
      "label": "a",
      "summary": "install P writes ork wave tick P"
    },
    {
      "label": "b",
      "summary": "tick resolves project from cwd"
    },
    {
      "label": "c",
      "summary": "tick reports every registered project"
    }
  ],
  "recommendation": {
    "label": "a"
  },
  "decision": "c",
  "rationale": "Jon chose option c via the coordinator, session 2026-12-11: ork wave tick with no P reports every project; ork ai hook --install takes no project.",
  "refs": [
    "S1760",
    "S1761"
  ],
  "history": [
    {
      "date": "2026-12-11",
      "event": "ask"
    },
    {
      "date": "2026-12-11",
      "event": "decide"
    }
  ]
}
---
