---
{
  "id": 1299,
  "title": "Spec draft of S2073 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2073-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "The sections above assume a mode of `ork api tests`, with the option's spelling left open. Choosing option 2 needs a redraft.\n\nOne command was blocked and was not run again: `slicer config changelog_categories --root /home/jon/code/squalor-xyz/ork`, denied with \"Permission for this tool use was denied. It requires approval, and this session has no approval surface — nobody can answer a permission prompt here — so it was denied automatically.\" The value came from `ork api config changelog_categories` instead, which printed `[]`.\n\nQuestion: How should a role reproduce a failure that needs a symlinked TMPDIR?\nOptions:\n1. tests-flag: add `ork api tests --symlink-tmpdir`, which builds the link, runs go test under it and removes it; no allowlist change\n2. ln-allow: allow a symlink command limited to the role temp dir; this alone does not set TMPDIR for go test\n3. both: add the flag and also allow the symlink command, which widens the role allowlist\nRecommend: 1 - it covers the S2072 case in one command and follows the `--ci-path` pattern without widening permissions\nDecision key: roles.symlink-tmpdir-repro",
  "decision": "Option 1, tests-flag: add `ork api tests --symlink-tmpdir`, which builds the link, runs go test under it and removes it; no allowlist change.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-17). It widens no permission.",
  "refs": [
    "S2073"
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
