---
{
  "id": 923,
  "title": "How does ork know the project's own CLI that the spec check may run with --help (S1090)?",
  "status": "decided",
  "key": "roles.spec-check-help-command",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "adj 918 lets the spec check run read-only --help of the project's own CLI. A read-only role takes no per-project allowlist (ResolvePermission), and ork has no record of a project's CLI; for slicer it is PYTHONPATH=src python3 -m slicer (its implementer entry), for ork it is ork or go run ./cmd/ork.",
  "options": [
    {
      "label": "registry-field",
      "summary": "a new optional registry field help_command, set with ork projects set NAME --help-command CMD; a claude or claude-local spec check gets Bash(CMD --help) and Bash(CMD * --help), and its brief names them"
    },
    {
      "label": "derive",
      "summary": "derive the forms from the implementer allowlist's Bash(X *) entries (unsafe: rm * --help on a BSD rm removes files)"
    },
    {
      "label": "fixed",
      "summary": "only the installed slicer form that the read-only list already has (Bash(slicer * --help))"
    }
  ],
  "recommendation": {
    "label": "registry-field",
    "reasoning": "Explicit, per project, and no entry is widened by guesswork; the derive option can admit a write."
  },
  "decision": "registry-field",
  "rationale": "Jon, session 1783f04d, 2026-12-04, interactive question prompt: picked 'Registry field (Recommended)'.",
  "refs": [
    "S1090"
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
