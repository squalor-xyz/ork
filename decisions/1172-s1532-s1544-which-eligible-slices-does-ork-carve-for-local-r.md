---
{
  "id": 1172,
  "title": "S1532/S1544: which eligible slices does ork carve for local runs? (revisited)",
  "status": "decided",
  "key": "launch.local-carve-scope-v2",
  "asked_by": "Jon Robbins",
  "decided_by": "Jon Robbins",
  "via": "AskUserQuestion, session 2026-12-13",
  "created": "2026-12-13",
  "decided_at": "2026-12-13",
  "options": [
    {
      "label": "above-s",
      "summary": "only slices above size S"
    },
    {
      "label": "every",
      "summary": "every eligible slice"
    }
  ],
  "recommendation": {
    "label": "every",
    "reasoning": "Jon revisited adj 1084 on 2026-12-13"
  },
  "decision": "every",
  "rationale": "session 2026-12-13, Jon chose: carve local runs for every eligible slice, not only above size S",
  "supersedes": [
    1084
  ],
  "narrowed_by": [
    {
      "id": 1475,
      "scope": "for size S the carve is optional, to reduce complexity; size M is always carved; size L only in the experiment"
    }
  ],
  "refs": [
    "S1532",
    "S1544"
  ],
  "history": [
    {
      "date": "2026-12-13",
      "event": "ask"
    },
    {
      "date": "2026-12-13",
      "event": "decide"
    },
    {
      "date": "2026-12-13",
      "event": "supersede",
      "note": "supersedes 1084"
    },
    {
      "date": "2026-12-30",
      "event": "narrow",
      "note": "by 1475: for size S the carve is optional, to reduce complexity; size M is always carved; size L only in the experiment"
    }
  ]
}
---
