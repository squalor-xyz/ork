---
{
  "id": 852,
  "title": "If the probe confirms the candidate, where does the codex UI pass run its commands from?",
  "status": "decided",
  "key": "ui.renders-dir-grant-codex-cwd",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-02",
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
  "decision": "renders-directory-as-`-c`,-as-",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): 'just go with your best suggestions ... Don't prompt me except for anything major'; opus/medium review 2026-12-02, medium confidence; adjusted from the ask's recommendation for 852. Worktree as -C would break read-only (design.md:1126-1129, adj 685); probes 05 and 11 show the -C workspace is writable.",
  "refs": [
    "S670"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    }
  ]
}
---
