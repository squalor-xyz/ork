---
{
  "id": 726,
  "title": "How tightly should the reviewer's cp grant be pinned?",
  "status": "decided",
  "key": "roles.reviewer-temp-copy",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "Globs cannot refuse a second cp source or -t DIR; cloud read-only Claude has no approval hook; S527 --root precedent (adj 541, 634).",
  "options": [
    {
      "label": "pinned-glob",
      "summary": "Bash(cp WORKTREE/* TMPDIR) only; residual flag and second-source cases stated in the code comment and tests"
    },
    {
      "label": "glob-plus-deny",
      "summary": "also --disallowedTools for cp -t, --target-directory and extra sources, plus a claude-local hook check"
    },
    {
      "label": "no-grant",
      "summary": "the reviewer builds the probe with Read and Write"
    }
  ],
  "recommendation": {
    "label": "pinned-glob",
    "reasoning": "Recommended in the interactive question."
  },
  "decision": "pinned-glob",
  "rationale": "Owner chose 'Pinned glob' in an interactive question, relay session 8d711f67, 2026-11-29.",
  "refs": [
    "S668"
  ],
  "history": [
    {
      "date": "2026-11-29",
      "event": "ask"
    },
    {
      "date": "2026-11-29",
      "event": "decide"
    }
  ]
}
---
