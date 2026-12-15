---
{
  "id": 1215,
  "title": "Where does ork get the tool-environment note for a role's brief?",
  "status": "decided",
  "key": "brief.tool-environment",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: Where does ork get the tool-environment note for a role's brief?\nOptions:\n1. Project AGENTS.md only: the project documents its venv, or \"needs a network install\", in its own `AGENTS.md`. Roles already load that file. ork changes no code, and this slice shrinks to a docs line.\n2. Per-project setting: ork reads a note or interpreter path from a project setting and prints it in a new brief section. The format and location of the setting are new interfaces.\n3. Failure detection: ork scans a role's report for `ModuleNotFoundError` and flags the check as blocked in the next brief. It never names a venv.\nRecommend: 1 - it adds no new interface, and `AGENTS.md` is already how prism's roles learn project rules.\nDecision key: brief.tool-environment",
  "decision": "Project AGENTS.md only: the project documents its venv, or \"needs a network install\", in its own `AGENTS.md`. Roles already load that file. ork changes no code, and this slice shrinks to a docs line.",
  "rationale": "Answered in ork on 2026-12-15: Where does ork get the tool-environment note for a role's brief? (S1814)",
  "refs": [
    "S1814"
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
