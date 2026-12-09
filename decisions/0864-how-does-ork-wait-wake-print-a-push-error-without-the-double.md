---
{
  "id": 864,
  "title": "How does ork wait --wake print a push error without the doubled git push prefix?",
  "status": "decided",
  "key": "cli.wake-push-error-text",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "S820: push: git push: git push: exit 128 spends about 30 of 80 columns (wake.go:74, wait.go:787).",
  "options": [
    {
      "label": "short-cause",
      "summary": "The daemon's push error is 'git push: exit N: STDERR' with no call text (bin and path); the CLI line drops a leading 'git push: ' so it reads 'push: exit N: STDERR'; --json keeps the daemon text"
    },
    {
      "label": "daemon-only",
      "summary": "Only drop the call text in the daemon; the CLI line stays 'push: git push: exit N: ...'"
    }
  ],
  "recommendation": {
    "label": "short-cause",
    "reasoning": "Both git push prefixes repeat the line label; the call text adds the git path and the project path. S803's rule that the daemon message starts with git push: still holds."
  },
  "decision": "short-cause",
  "rationale": "Standing delegation 2026-11-29 (\"just go with your best suggestions\"); routine call while speccing S820, 2026-12-02",
  "refs": [
    "S820"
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
