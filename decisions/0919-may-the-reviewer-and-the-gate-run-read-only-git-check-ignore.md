---
{
  "id": 919,
  "title": "May the reviewer and the gate run read-only git check-ignore?",
  "status": "decided",
  "key": "launch.reviewer-git-check-ignore",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "via": "interactive question, session 1783f04d",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "S1041 (S1040 retired into it): a reviewer was denied git -C WORKTREE check-ignore -- PATH. adj 94 pins only the implementer default list, so it is not superseded.",
  "options": [
    {
      "label": "add",
      "summary": "Bash(git check-ignore*) and the worktree-pinned Bash(git -C WORKTREE check-ignore*) for claude and claude-local reviewer and gate roles"
    },
    {
      "label": "leave",
      "summary": "keep it denied"
    }
  ],
  "recommendation": {
    "label": "add",
    "reasoning": "check-ignore writes nothing."
  },
  "decision": "add",
  "rationale": "Jon answered an interactive question, session 1783f04d, 2026-12-04, approving all four permission widenings: \"slicer implementer: ork api, Reviewer: python unittest, Spec check: CLI --help, Reviewer/gate: git check-ignore\".",
  "refs": [
    "S1041"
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
