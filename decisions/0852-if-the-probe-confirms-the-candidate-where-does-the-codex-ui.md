---
{
  "id": 852,
  "title": "If the probe confirms the candidate, where does the codex UI pass run its commands from?",
  "status": "open",
  "key": "ui.renders-dir-grant-codex-cwd",
  "asked_by": "Jon",
  "created": "2026-12-01",
  "context": "S670 spec draft, 2026-12-01.",
  "options": [
    {
      "label": "renders-directory-as-`-c`,-as-",
      "summary": "Renders directory as `-C`, as the slice text proposes: the worktree stays read-only, but the render and test commands must use `go -C DIR` because the working directory is the renders directory."
    },
    {
      "label": "worktree-as-`-c`,-renders-dire",
      "summary": "Worktree as `-C`, renders directory added as the one extra writable root: only if the probe shows the worktree stays read-only under that setting."
    }
  ],
  "recommendation": {
    "label": "worktree-as-`-c`,-renders-dire",
    "reasoning": "the brief's render commands already say \"run from the worktree\"; if the probe shows the worktree is writable under it, fall back to option 1."
  },
  "refs": [
    "S670"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    }
  ]
}
---
