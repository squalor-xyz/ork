---
{
  "id": 1330,
  "title": "Second spec draft of S2076 needs an owner answer (after adj 1302)",
  "status": "decided",
  "key": "autopilot.s2076-draft2",
  "tags": [
    "spec-ahead"
  ],
  "asked_by": "Claude",
  "decided_by": "Jon",
  "via": "interactive question, ork session 2026-12-19",
  "created": "2026-12-18",
  "decided_at": "2026-12-19",
  "context": "Question: For a subfolder project, where should the relay-run ledger calls be rooted? The slice says every call that gets the worktree root should move, but moving these would put the ledger on the branch, where the daemon does not read it.\nOptions:\n1. main: leave the relay-run calls as they are, so they keep reaching the main project folder's ledger\n2. branch: move them like the other calls, so the ledger is written in the branch's copy\nRecommend: 1 - the daemon reads relay runs from the project path, and a ledger on the branch would be invisible to it until landing.\nDecision key: engine.ledger-slicer-root\n\nQuestion: How should `ork api spec` and `ork api config` learn the project folder? They run in the worktree root and do not ask the daemon.\nOptions:\n1. flag: add `--root DIR`, accepted only for a folder inside the current git worktree; the brief tells roles to pass it\n2. env: ork sets an environment variable with the folder for the role session\n3. discover: the commands look for the one `.slicer` folder in the worktree\nRecommend: 1 - it works for every vendor and matches the slicer commands. The env variables ork declares reach Claude rounds only, and discovery is ambiguous in a repo with several projects. The existing allowlist would then permit a read-only command that names a root, which is why the folder is restricted.\nDecision key: engine.api-project-folder",
  "decision": "main: relay-run ledger calls stay rooted at the main project folder; flag: ork api spec/config get --root DIR, accepted only for a folder inside the current worktree, and the brief tells roles to pass it.",
  "rationale": "Jon chose 'Main + --root flag (Recommended)'.",
  "refs": [
    "S2076"
  ],
  "history": [
    {
      "date": "2026-12-18",
      "event": "ask"
    },
    {
      "date": "2026-12-19",
      "event": "decide"
    }
  ]
}
---
