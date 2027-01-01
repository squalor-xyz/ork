---
{
  "id": 1555,
  "title": "Spec draft of S1767 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1767-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: S1767's flag already exists since S1372 and S1831. Retire it, or add an earlier flag?\nRoutine: yes\nS1761's run (2026-12-11) came before S1372 landed (2026-12-21). Option 2 or 3 needs a new spec draft, because these sections describe option 1.\nOptions:\n1. Retire as covered: no code change; the UI brief, gate brief and approval card already flag the missing fixture.\n2. Flag at spec check: when Files adds a new `internal/cli` source file and omits `render_test.go`, tell the spec check to add a fixture, so the implementer writes it. This misses subcommands added to existing files.\n3. Widen the UI flag: also name the candidate case for a file no fixture maps when the diff edits `render_test.go` without adding a fixture row.\nRecommend: 1 - the reported case is covered and tested, and I found no later report in this draft that calls for more.\nDecision key: ui.cli-fixture-early-flag",
  "decision": "ui.cli-fixture-early-flag: 1 - Retire as covered",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1767 needs an owner answer",
  "refs": [
    "S1767"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    },
    {
      "date": "2026-12-31",
      "event": "decide"
    }
  ]
}
---
