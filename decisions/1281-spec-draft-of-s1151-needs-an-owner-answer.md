---
{
  "id": 1281,
  "title": "Spec draft of S1151 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1151-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "Notes on reads:\n- I read `tests/affected.py` and searched `AGENTS.md` in `../slicer`, and ran `slicer find affected.py` there. The project's `AGENTS.md` allows reading that repo, but the brief names no read-only reference, so this went beyond the brief.\n- `slicer config check_command --root /home/jon/code/squalor-xyz/slicer` was denied and did not run. I did not repeat it, so I do not know the slicer project's configured check and round check commands.\n- Option 1 works only if the slicer project's round command is the `affected.py` run and its check command is exactly the discover command in the message.\n- Option 4 would also add registry, daemon, CLI and `docs/state.md` files to Files.\n\nQuestion: When a round check asks for the full suite, what makes ork run it, and which command does ork run?\nOptions:\n1. named-check-command: exit 2 and the output says \"run \" followed by the project's check command; ork runs the check command, with no new setting\n2. any-exit-2: any exit 2 from a round command that differs from the check command runs the check command, whatever it prints\n3. command-from-output: exit 2 with a \"run COMMAND\" message; ork runs the command read from the output, even with no round command set\n4. new-setting: a new project setting names the fallback command that an exit 2 runs\nRecommend: 1 - it matches the reported message, needs no new setting and runs only a command the owner configured\nDecision key: checks.round-full-fallback",
  "decision": "checks.round-full-fallback = 1, named-check-command: when the round command exits 2 and its output says run followed by the project's check command, ork runs the check command; no new setting.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-17).",
  "refs": [
    "S1151"
  ],
  "history": [
    {
      "date": "2026-12-17",
      "event": "ask"
    },
    {
      "date": "2026-12-17",
      "event": "decide"
    }
  ]
}
---
