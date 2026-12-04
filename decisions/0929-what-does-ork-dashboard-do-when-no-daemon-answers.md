---
{
  "id": 929,
  "title": "What does ork dashboard do when no daemon answers?",
  "status": "decided",
  "key": "dashboard.no-daemon",
  "tags": [
    "stats"
  ],
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "adj 925 takes the rows from the daemon's status. App.connect (internal/cli/cli.go) starts the daemon when none answers, as ork status and ork stats --serve do; it can still fail (no start hook, start error, timeout).",
  "options": [
    {
      "label": "start-then-partial",
      "summary": "connect as ork status does (start the daemon when none answers); if that still fails, build the page from the registry and the run store alone, with one 'Live data incomplete' line and 'Not known' in each live section, as the S892 page does; the served page retries every 30 s",
      "tradeoffs": "Always shows something; two code paths for the rows"
    },
    {
      "label": "start-or-fail",
      "summary": "start the daemon when none answers; if it still fails, exit with the connect error and serve nothing",
      "tradeoffs": "Simplest; no page while the daemon is down"
    },
    {
      "label": "never-start",
      "summary": "never start the daemon; without one, build from the registry and run store only",
      "tradeoffs": "Does not wake an idle daemon; live rows missing more often"
    }
  ],
  "recommendation": {
    "label": "start-then-partial",
    "reasoning": "Matches ork status and ork stats --serve (followDaemon, AddLiveError); landings and caps come from files and need no daemon."
  },
  "decision": "start-then-partial",
  "rationale": "Jon, session 1783f04d, 2026-12-04, interactive question prompt: picked 'Start it, else partial page (Recommended)'.",
  "refs": [
    "924",
    "925"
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
