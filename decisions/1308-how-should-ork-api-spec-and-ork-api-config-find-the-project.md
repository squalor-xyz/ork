---
{
  "id": 1308,
  "title": "How should `ork api spec` and `ork api config` find the project folder when a role runs them at the worktree root? They take no `--root` flag today.",
  "status": "decided",
  "key": "engine.api-project-root",
  "asked_by": "Jon Robbins",
  "decided_by": "Jon Robbins",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "Question: How should `ork api spec` and `ork api config` find the project folder when a role runs them at the worktree root? They take no `--root` flag today.\nOptions:\n1. Root flag: both commands take `--root DIR`, and the brief prints it for a subfolder project.\n2. Registry lookup: the commands find the registered project from the current folder's main checkout, which is ambiguous when one repo holds several projects.\n3. Environment variable: the daemon sets the folder for each role session, but today only claude rounds get such variables.\nRecommend: 1 - It matches \"Root in commands\" (adj 1305), is explicit, works for every vendor, and handles several projects in one repo.\nDecision key: engine.api-project-root",
  "decision": "Root flag: both commands take `--root DIR`, and the brief prints it for a subfolder project.",
  "rationale": "Answered in ork on 2026-12-17: How should `ork api spec` and `ork api config` find the project folder when a role runs them at the worktree root? They take no `--root` flag today. (S2076)",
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
