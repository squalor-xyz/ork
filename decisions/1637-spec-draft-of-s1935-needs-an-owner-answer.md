---
{
  "id": 1637,
  "title": "Spec draft of S1935 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1935-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: Which Check commands should the spec check probe with --help?\nRoutine: yes\nork's daemon runs these probes itself, from spec text the owner may not have read yet, so the set of tools matters. A project's own CLI can gain a subcommand in the very slice being checked, and probing the installed build would then hold that slice wrongly.\nOptions:\n1. slicer and adj: a fixed list of the two tracking tools; no other command is run.\n2. Add help_command: also probe the project's `help_command` prefix, which catches its own CLI's typos but holds a slice that adds a new subcommand.\n3. Any command: probe every Check command on PATH that has a subcommand word; widest cover, but runs arbitrary programs and misreads tools such as go, whose help exits non-zero.\nRecommend: 1 - it covers the three failures seen, runs only known tools and cannot hold a slice for a subcommand that slice is about to add.\nDecision key: spec.check-subcommand-probe",
  "decision": "spec.check-subcommand-probe: 1 - slicer and adj",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1935 needs an owner answer",
  "refs": [
    "S1935"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    },
    {
      "date": "2027-01-01",
      "event": "decide"
    }
  ]
}
---
