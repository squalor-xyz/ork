---
{
  "id": 1295,
  "title": "Spec draft of S1181 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1181-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "Two things were not checked:\n- Slicer project settings: the command ork projects show slicer was denied (\"This command requires approval\"), so I do not know whether tests/affected.py is already listed.\n- The script itself: I did not read tests/affected.py, because it is outside the worktree. I do not know whether it runs under -I.\n\nThe command slicer --root /home/jon/code/squalor-xyz/ork find \"allowlist\" was also denied. I had put --root before the subcommand, against the project rule. A later slicer find with --root after the subcommand ran.\n\nQuestion: Is the reviewer_scripts setting from S1123 enough for this slice?\nOptions:\n1. docs-and-setting: keep this small docs slice, and you add tests/affected.py to slicer's reviewer_scripts; the implementer can edit that script and the reviewer runs it with any arguments (the risk accepted in adj 1266)\n2. retire: add the setting yourself and retire S1181 with no repo change\n3. widen: also let a reviewer or gate run a named script without -I -B, if affected.py fails in isolated mode; the spec would need to be redrafted with code and tests\nRecommend: 1 - it uses the grant already decided, and the HUMAN CHECK shows whether isolated mode works for this script\nDecision key: launch.reviewer-affected-tests",
  "decision": "launch.reviewer-affected-tests = 1, docs-and-setting: add tests/affected.py to slicer's reviewer_scripts and keep S1181 as a small docs slice.",
  "rationale": "Jon chose this option in the orchestrator session on 2026-12-17 (interactive question).",
  "refs": [
    "S1181"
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
