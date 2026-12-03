---
{
  "id": 888,
  "title": "Base overlays: what does 'turn off only the new behavior' revert for a changed product file?",
  "status": "decided",
  "key": "baseoverlay.api-kept-scope",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "adj 873, 875 and 886 (owner: one combined slice, S900) ask for a base overlay that fails on behavior, not on build. Code cannot tell which body change is the new behavior. S900's draft follows option per-file. Limit of per-file: changed type/var/const declarations stay at base, so a test reading a new struct field still fails to build (vet reports it).",
  "options": [
    {
      "label": "per-file",
      "summary": "One vetted Base bodies line per non-new product file: every function body from the base, the slice's changed signatures and new declarations from the branch. Deterministic; covers the S781, S820 and S887 evidence."
    },
    {
      "label": "per-function",
      "summary": "One overlay per changed function. Finer, but many more vet calls and lines."
    },
    {
      "label": "drop",
      "summary": "Leave this part out of S900 and file a follow-up."
    }
  ],
  "recommendation": {
    "label": "per-file",
    "reasoning": "Deterministic and covers all three cited runs with one line per file."
  },
  "decision": "per-file",
  "rationale": "Jon in the wave session 2026-12-02, on the dashboard's Needs you list: 'Answer all those questions for me'; the recommended option is taken.",
  "refs": [
    "S900"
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
