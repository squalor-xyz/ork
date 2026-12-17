---
{
  "id": 1305,
  "title": "How should a role's own slicer commands reach the branch's .slicer in a subfolder project?",
  "status": "decided",
  "key": "engine.role-slicer-root",
  "asked_by": "Jon Robbins",
  "decided_by": "Jon Robbins",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "Question: How should a role's own slicer commands reach the branch's .slicer in a subfolder project?\nOptions:\n1. Root in commands: the brief tells roles to add --root with the project folder, ork's printed commands carry it, and ork api spec and config read the same folder\n2. Start in folder: role sessions start in the project folder of the worktree, so plain slicer commands work, but session paths and permissions change\n3. Engine only: fix only ork's own slicer calls here and file a follow-up for role commands, which keep reading and writing main until then\nRecommend: 1 - it keeps the session at the worktree root as docs/design.md states today, though it relies on roles following the brief\nDecision key: engine.role-slicer-root",
  "decision": "Root in commands: the brief tells roles to add --root with the project folder, ork's printed commands carry it, and ork api spec and config read the same folder",
  "rationale": "Answered in ork on 2026-12-17: How should a role's own slicer commands reach the branch's .slicer in a subfolder project? (S2076)",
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
