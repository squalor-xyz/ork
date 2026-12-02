---
{
  "id": 859,
  "title": "Is a live relay report server in scope for v1.3 (S859), and how would it listen?",
  "status": "decided",
  "key": "stats.report-live-scope",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "adj 849 decided none for now and said reopen with a new ask (scope, TCP listener, token) before specifying S859; S859 is in v1.3.",
  "options": [
    {
      "label": "foreground-serve",
      "summary": "A foreground 'ork stats --serve' that subscribes to the daemon socket and serves the page on 127.0.0.1 with a random URL token and a Host check; the daemon itself opens no TCP port"
    },
    {
      "label": "daemon-listener",
      "summary": "The daemon serves the page and data on 127.0.0.1 with a URL token and Host check, and stays up while a browser subscribes"
    },
    {
      "label": "drop",
      "summary": "Drop S859; S839's self-refreshing static page is enough (adj 849)"
    }
  ],
  "recommendation": {
    "label": "foreground-serve",
    "reasoning": "A daemon TCP listener is a security regression versus the 0600 unix socket and fights the idle exit (docs/design.md:27-31); a foreground command keeps the daemon socket-only and ends when the owner closes it. PROJECT.md:130 lists a web front end under After v1, so the scope call is Jon's."
  },
  "decision": "foreground-serve",
  "rationale": "Owner chose 'Foreground serve (Recommended)' in an interactive question, relay session 2026-12-02.",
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
