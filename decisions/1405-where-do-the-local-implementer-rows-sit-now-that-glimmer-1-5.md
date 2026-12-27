---
{
  "id": 1405,
  "title": "Where do the local implementer rows sit now that Glimmer 1.5 runs on oMLX?",
  "status": "decided",
  "key": "roles.local-model.row-order",
  "asked_by": "Claude",
  "decided_by": "Jon",
  "recorded_by": "Claude",
  "via": "chat reply, Claude Code session on the Studio, 2026-12-27",
  "created": "2026-12-27",
  "decided_at": "2026-12-27",
  "context": "Follows adj 1404. adj 1343 paused the local rows until a stall was captured and an A/B trial had run.",
  "options": [
    {
      "label": "glimmer-first-small",
      "summary": "glimmer15 through claude-local is first choice for well-specified size S slices, ahead of Haiku, and takes over the sliver and split-part local rows in their current place"
    },
    {
      "label": "glimmer-fallback",
      "summary": "keep glimmer15 behind Haiku and leave the sliver and split-part rows on the paused codex-local"
    }
  ],
  "recommendation": {
    "label": "glimmer-fallback",
    "reasoning": "Wait until Glimmer has done a few real slices; slivers and split parts were not tested."
  },
  "decision": "glimmer-first-small",
  "rationale": "Asked whether Glimmer should go ahead of Haiku for small slices, and whether it should also take over the sliver and split-part rows (r41, r43), Jon answered '1. Yes. 2. Yes' (2026-12-27).",
  "supersedes": [
    1343
  ],
  "refs": [
    "S2137"
  ],
  "history": [
    {
      "date": "2026-12-27",
      "event": "ask"
    },
    {
      "date": "2026-12-27",
      "event": "decide"
    },
    {
      "date": "2026-12-27",
      "event": "supersede",
      "note": "supersedes 1343"
    }
  ]
}
---
