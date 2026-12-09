---
{
  "id": 834,
  "title": "Which backticked Check entries does the normalizer take out of backticks?",
  "status": "decided",
  "key": "draft.check-prose-backticks",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "S808 spec draft, 2026-12-01.",
  "options": [
    {
      "label": "fixed-first-word-list",
      "summary": "Fixed first-word list: spans whose first word is not go, gofmt, git, slicer, adj, ork or rg become plain prose (as `fixcheck.py` does, plus ork)."
    },
    {
      "label": "lint's-runnable-test",
      "summary": "Lint's runnable test: spans the Check lint calls not runnable (the first word is not on PATH, an executable in the worktree, or a `(new)` Files path) become plain prose."
    },
    {
      "label": "none",
      "summary": "None: backticks stay as the role wrote them, and the lint's problem still blocks the section."
    }
  ],
  "recommendation": {
    "label": "lint's-runnable-test",
    "reasoning": "it needs no hardcoded word list, so it works for projects that use other tools, and a test name or file name stops counting as a command."
  },
  "decision": "lint's-runnable-test",
  "rationale": "Jon, session 8d711f67, 2026-12-01, AskUserQuestion 'Take recommendations (Recommended)' for S808's design questions; chose the recommendation.",
  "refs": [
    "S808"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    },
    {
      "date": "2026-12-01",
      "event": "decide"
    }
  ]
}
---
