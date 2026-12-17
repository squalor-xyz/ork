---
{
  "id": 1261,
  "title": "Spec draft of S2004 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2004-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "The Files, Failing tests and Implement sections carry both options. They can be cut to one once you answer.\n\nQuestion: How does a spec check get the `ork ai feedback` definition?\nOptions:\n1. allowlist: allow exactly `ork ai feedback` for the claude and claude-local spec check; this widens the allowlist by one read-only command and does nothing for codex or grok rows\n2. brief: put the entry text in the spec check brief when a checked slice names the command; no allowlist change, works for every vendor, and moves the text file into the engine package\nRecommend: 1 - it is one exact entry for a command that only prints embedded text, like the `git --version` grant, and it fixes the denial that was reported\nDecision key: roles.spec-check-feedback",
  "decision": "Option 1, allowlist: allow exactly ork ai feedback; same change as adj 1260 (S2003).",
  "rationale": "Owner answer (Jon Robbins, ork session 2026-12-16, AskUserQuestion): picked \"ork ai feedback\", \"slicer status\" and \"go tool cover -func\" for the allowlist.",
  "refs": [
    "S2004"
  ],
  "history": [
    {
      "date": "2026-12-16",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "decide"
    }
  ]
}
---
