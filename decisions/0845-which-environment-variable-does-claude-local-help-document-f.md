---
{
  "id": 845,
  "title": "Which environment variable does `claude-local --help` document for a thinking-token budget?",
  "status": "decided",
  "key": "roles.local-thinking-cap-var",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "Question: Which environment variable does `claude-local --help` document for a thinking-token budget?\nOptions:\n1. Give the name: the owner pastes the variable name (or the relevant help lines) and a next round finishes steps 1, 2, 8 and 9.\n2. Re-run with access: run the implementer where `claude-local --help` is allowed, so it reads the help itself, as the slice says.\n3. Drop the cap: land the engine half only and file the cap as a follow-up slice.\nRecommend: 2 - the slice requires the name to come from the help, and a pasted name would be unverified.\nDecision key: roles.local-thinking-cap-var",
  "decision": "Drop the cap: land the engine half only and file the cap as a follow-up slice. I ran claude-local --help: it documents no thinking-token variable (only --effort and --autocompact), so the slice's own stop rule applies.",
  "rationale": "Answered in ork on 2026-12-02: Which environment variable does `claude-local --help` document for a thinking-token budget?",
  "refs": [
    "S841"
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
