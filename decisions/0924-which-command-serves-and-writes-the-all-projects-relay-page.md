---
{
  "id": 924,
  "title": "Which command serves and writes the all-projects relay page?",
  "status": "decided",
  "key": "dashboard.command",
  "tags": [
    "stats",
    "ui"
  ],
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "via": "answer to a question batch, session 1783f04d",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "2026-12-04: the all-projects relay page is hand-built (.scratch/projects-snapshot.py and .scratch/projects-dash/index.html, run by the outer session). The per-project page is ork stats --report/--serve (adj 828, 859, 880, 881). Jon asked for ork's own code to produce the all-projects page.",
  "options": [
    {
      "label": "dashboard-cmd",
      "summary": "a new ork dashboard command: with no flag it serves the page live (as adj 859, 880, 881: foreground, 127.0.0.1 only, URL token, Host check, random port, --addr, SSE, stdlib net/http); --html [--out DIR] writes a static page instead; --all (the default) covers every registered project; --project NAME serves or writes the per-project relay report page"
    },
    {
      "label": "stats-flag",
      "summary": "add --all to ork stats --report and ork stats --serve"
    }
  ],
  "recommendation": {
    "label": "dashboard-cmd",
    "reasoning": "Jon's words; one command for the web outputs, reusing the S859 server."
  },
  "decision": "dashboard-cmd",
  "rationale": "Jon, session 1783f04d, 2026-12-04: '2nd page on the same server rec is fine. but maybe we should make the command `ork dashboard` which serves as default. or like `ork dashboard --html` to gen a static page. `ork dashboard --all` (all is default). `ork dashboard --project foo` for a specific project. follow?' The server rules of adj 859, 880 and 881 carry over to ork dashboard unchanged.",
  "supersedes": [
    849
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
      "note": "supersedes 849"
    }
  ]
}
---
