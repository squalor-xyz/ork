---
{
  "id": 881,
  "title": "Which port does ork stats --serve (S859) listen on?",
  "status": "decided",
  "key": "stats.report-live-port",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "adj 859 chose a foreground ork stats --serve on 127.0.0.1 with a URL token and Host check. The S859 draft needs the port rule.",
  "options": [
    {
      "label": "random-with-addr",
      "summary": "A random free loopback port by default, printed in the URL; --addr 127.0.0.1:PORT picks one; a non-loopback host is refused",
      "tradeoffs": "Never collides; the URL changes per start, which the random token does anyway"
    },
    {
      "label": "fixed-default",
      "summary": "A fixed default port (for example 7788) with --addr to override",
      "tradeoffs": "A stable bookmark minus the token; can collide with another program"
    },
    {
      "label": "setting",
      "summary": "A port in ork settings",
      "tradeoffs": "Adds a setting for one command"
    }
  ],
  "recommendation": {
    "label": "random-with-addr",
    "reasoning": "The token already changes per start, so a fixed port buys no stable URL; a random port never collides."
  },
  "decision": "random-with-addr",
  "rationale": "Standing delegation 2026-11-29: take the recommendation on routine owner questions ('just go with your best suggestions ... Don't prompt me except for anything major'); recorded by Claude in the wave session 2026-12-02.",
  "refs": [
    "S859"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    }
  ]
}
---
