---
{
  "id": 1302,
  "title": "Spec draft of S2076 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2076-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "The slice marks its possible fix as not decided. The sections above cover only ork's own slicer calls. Role sessions start at the worktree root and run `slicer` without `--root`, so their reads and writes still reach main until this is decided.\n\nQuestion: How should role sessions in a subfolder project reach the branch's .slicer?\nOptions:\n1. brief-root: the brief's Check folder section (`BuildBrief`) also tells the role to put `--root FOLDER` after the subcommand of every slicer command, with a brief test.\n2. ork-only: S2076 fixes only ork's own calls; role tracking writes keep going to main until a follow-up slice.\n3. rewrite-commands: ork adds `--root FOLDER` to each slicer command it writes into prompts and briefs, and also states the rule for the role's own commands.\nRecommend: 1 - it extends the section adj 1193 already chose for subfolder projects and leaves root-project briefs unchanged.\nDecision key: engine.role-slicer-root",
  "decision": "Option 1, brief-root: the brief's Check folder section (BuildBrief) also tells the role to put --root FOLDER after the subcommand of every slicer command, with a brief test.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-17).",
  "refs": [
    "S2076"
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
