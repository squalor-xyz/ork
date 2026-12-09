---
{
  "id": 917,
  "title": "May claude reviewer and gate roles run python3 -m unittest Check commands?",
  "status": "decided",
  "key": "roles.reviewer-gate-python-unittest",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "via": "interactive question, session 1783f04d",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "S996 marks implementer-runnable Check commands that the claude read-only allowlist denies; in the slicer project those are python3 -m unittest commands. Read-only roles take no per-project allowlist (ResolvePermission in internal/engine/perm.go errors on one), so this is an ork code change. Option B of S996.",
  "options": [
    {
      "label": "add",
      "summary": "claude and claude-local reviewer and gate roles get Bash(python3 -m unittest*) beside the read-only allowlist"
    },
    {
      "label": "leave",
      "summary": "keep the S996 denied marker only"
    }
  ],
  "recommendation": {
    "label": "add",
    "reasoning": "It is the form the slicer project's checks use; it runs tests as go test already does."
  },
  "decision": "add",
  "rationale": "Jon answered an interactive question, session 1783f04d, 2026-12-04, approving all four permission widenings: \"slicer implementer: ork api, Reviewer: python unittest, Spec check: CLI --help, Reviewer/gate: git check-ignore\".",
  "refs": [
    "S996"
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
