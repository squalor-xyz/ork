---
{
  "id": 977,
  "title": "How should the UI pass see the drawn dashboard?",
  "status": "decided",
  "key": "ui.pass-dashboard-render",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-06 ~09:10 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-06",
  "options": [
    {
      "label": "screenshot",
      "summary": "headless browser screenshot (new tool)"
    },
    {
      "label": "text",
      "summary": "text render of the HTML (charts not shown)"
    },
    {
      "label": "none",
      "summary": "keep reading source"
    }
  ],
  "recommendation": {
    "label": "text",
    "reasoning": "No new tool; covers layout and copy, not charts."
  },
  "decision": "text",
  "rationale": "Jon chose 'text' for adj 977 in the AskUserQuestion batch of 2026-12-06.",
  "refs": [
    "S1284"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    },
    {
      "date": "2026-12-06",
      "event": "decide"
    }
  ]
}
---
