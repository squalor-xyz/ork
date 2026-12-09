---
{
  "id": 928,
  "title": "What does the word dashboard name in ork?",
  "status": "decided",
  "key": "terms.dashboard",
  "tags": [
    "docs",
    "ui"
  ],
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "via": "chat reply, session 1783f04d",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "PROJECT.md, README.md, cmd/ork/main.go and docs/dashboard.md call the terminal UI the dashboard. adj 924 adds ork dashboard for web outputs.",
  "options": [
    {
      "label": "web-only",
      "summary": "dashboard names only the web outputs of ork dashboard (the served page and the static page); the terminal UI is called the TUI everywhere (docs, help, view titles, prompts, briefs)"
    },
    {
      "label": "both",
      "summary": "dashboard covers the terminal UI and the web page; the glossary says so"
    }
  ],
  "recommendation": {
    "label": "both",
    "reasoning": "Earlier answer to Jon; he replaced it."
  },
  "decision": "web-only",
  "rationale": "Jon, session 1783f04d, 2026-12-04: 'i'd get rid of the old commands, and call the tui 'TUI' or something else, and reserve dashboard for these outputs'. Existing dash.* and ui.* keys stay as keys.",
  "refs": [
    "924"
  ],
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
