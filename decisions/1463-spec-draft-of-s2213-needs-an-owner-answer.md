---
{
  "id": 1463,
  "title": "Spec draft of S2213 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2213-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "standing delegation, orchestrator session 2026-12-29",
  "created": "2026-12-29",
  "decided_at": "2026-12-29",
  "context": "Question: What does ork daemon restart do when its shell's PATH lacks existing folders of the saved PATH?\nIt applies to a plain restart, `--rebuild` and `--drain`. Agents and wave ticks run these with no one at a terminal.\nOptions:\n1. keep-with-flag: save the shell's PATH plus the missing folders at the end, name them in a warning, and add a `--drop-path` flag that drops them on purpose\n2. keep-no-flag: keep and name them the same way, with no new flag; to drop one, delete the daemon-path file and restart\n3. refuse: stop nothing, name the folders and exit non-zero until the command is rerun with `--keep-path` or `--drop-path`\nRecommend: 1 - unattended restarts keep working and lose no tools, and a deliberate removal stays one command.\nDecision key: restart.path-drop",
  "decision": "keep-with-flag: save the shell's PATH plus the missing folders at the end, name them in a warning, and add --drop-path to drop them on purpose",
  "rationale": "Unattended restarts keep working and lose no tools, and a deliberate removal stays one command (routine recommendation taken under Jon's standing delegation; session 2026-12-29)",
  "refs": [
    "S2213"
  ],
  "history": [
    {
      "date": "2026-12-29",
      "event": "ask"
    },
    {
      "date": "2026-12-29",
      "event": "decide"
    }
  ]
}
---
