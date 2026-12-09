---
{
  "id": 907,
  "title": "Run tests in CI on every push to main and on PRs?",
  "status": "decided",
  "key": "ci.workflow",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-03",
  "decided_at": "2026-12-03",
  "context": "v1.2.0 release dry run 47144842672",
  "options": [
    {
      "label": "ubuntu",
      "summary": "ci.yml on push/PR, ubuntu-latest only"
    },
    {
      "label": "both",
      "summary": "ci.yml on ubuntu and macOS"
    },
    {
      "label": "none",
      "summary": "test only in the release workflow"
    }
  ],
  "recommendation": {
    "label": "ubuntu",
    "reasoning": "No tests ran on CI between v1.1.0 and the v1.2.0 dry run, which failed on 11 tests that need local binaries plus an engine timeout under -race."
  },
  "decision": "ubuntu",
  "rationale": "Session 1783f04d, 2026-12-03: Jon picked 'File it, ubuntu only (Recommended)' for a ci.yml workflow on push to main and PRs.",
  "refs": [
    "S970"
  ],
  "history": [
    {
      "date": "2026-12-03",
      "event": "ask"
    },
    {
      "date": "2026-12-03",
      "event": "decide"
    }
  ]
}
---
