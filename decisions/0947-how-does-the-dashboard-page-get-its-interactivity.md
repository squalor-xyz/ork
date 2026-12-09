---
{
  "id": 947,
  "title": "How does the dashboard page get its interactivity?",
  "status": "decided",
  "key": "ui.dashboard-interactivity",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "ork allows Bubble Tea, Lip Gloss and Bubbles only; any other dependency needs owner approval.",
  "options": [
    {
      "label": "plain-js-svg",
      "summary": "Hand-written JavaScript and inline SVG in the embedded Go template; no chart library"
    },
    {
      "label": "vendored-lib",
      "summary": "Embed a FLOSS chart library such as d3"
    }
  ],
  "recommendation": {
    "label": "plain-js-svg",
    "reasoning": "No new dependency, works offline."
  },
  "decision": "plain-js-svg",
  "rationale": "Jon, session 1783f04d, 2026-12-04, interactive question prompt: picked 'Plain JS + SVG (Recommended)'.",
  "history": [
    {
      "date": "2026-12-04",
      "event": "ask"
    },
    {
      "date": "2026-12-04",
      "event": "decide"
    }
  ]
}
---
