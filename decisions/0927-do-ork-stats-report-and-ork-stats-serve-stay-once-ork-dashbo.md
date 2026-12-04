---
{
  "id": 927,
  "title": "Do ork stats --report and ork stats --serve stay once ork dashboard exists?",
  "status": "decided",
  "key": "dashboard.old-commands",
  "tags": [
    "stats"
  ],
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "via": "chat reply, session 1783f04d",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "adj 828 put the per-project report on ork stats --report; adj 859 put the live page on ork stats --serve. adj 924 adds ork dashboard, whose --project NAME serves or writes the same per-project page.",
  "options": [
    {
      "label": "remove",
      "summary": "remove ork stats --report [--html|--out|--release] and ork stats --serve [--addr]; their behavior and tests move to ork dashboard --project NAME; the other ork stats modes stay"
    },
    {
      "label": "keep",
      "summary": "keep both as they are, beside ork dashboard"
    }
  ],
  "recommendation": {
    "label": "keep",
    "reasoning": "Earlier answer to Jon; he replaced it."
  },
  "decision": "remove",
  "rationale": "Jon, session 1783f04d, 2026-12-04: 'i'd get rid of the old commands, and call the tui 'TUI' or something else, and reserve dashboard for these outputs'. This replaces the earlier answer that kept them. How old flags fail for users (an error naming ork dashboard, or removal outright) is open in dashboard.old-flags.",
  "supersedes": [
    828
  ],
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
    },
    {
      "date": "2026-12-04",
      "event": "supersede",
      "note": "supersedes 828"
    }
  ]
}
---
