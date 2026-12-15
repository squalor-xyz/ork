---
{
  "id": 1202,
  "title": "Where does the list of helper binaries per vendor come from?",
  "status": "decided",
  "key": "engine.vendor-helper-preflight",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: Where does the list of helper binaries per vendor come from?\nOptions:\n1. Hardcoded: a table in `internal/engine/helpers.go`, with codex listing `codex-code-mode-host`. This is the only helper named in the evidence; I could not find any other in the repo or confirm what else codex needs.\n2. Project config: a per-vendor helper list in the project registry or lineup settings, so the owner adds helpers without a rebuild.\n3. Discover: probe the vendor CLI (for example a `--version` call) and treat a spawn failure as the signal. This needs no list, but it adds a process start per round.\nRecommend: 1 - smallest change, matches the one observed failure, and can move to config later.\nDecision key: engine.vendor-helper-preflight",
  "decision": "Hardcoded: a table in `internal/engine/helpers.go`, with codex listing `codex-code-mode-host`. This is the only helper named in the evidence; I could not find any other in the repo or confirm what else codex needs.",
  "rationale": "Answered in ork on 2026-12-15: Where does the list of helper binaries per vendor come from? (S1805)",
  "refs": [
    "S1805"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    },
    {
      "date": "2026-12-15",
      "event": "decide"
    }
  ]
}
---
