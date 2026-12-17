---
{
  "id": 1264,
  "title": "Spec draft of S2008 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2008-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "Question: How should read-only roles handle `slicer status`?\nOptions:\n1. allow-read-only: add it to the shared read-only allowlist, so every read-only cloud and local role that uses that list can run it\n2. spec-check-only: add it for the spec check only, as the slice title words it\n3. brief-denied: add no allow rule, and have the spec-check brief say it is denied and to use `slicer list`\nRecommend: 1 - it only reads, matches the other slicer reads already on the shared list, and avoids a per-role exception\nDecision key: launch.read-only-slicer-status",
  "decision": "Option 1, allow-read-only: add slicer status to the shared read-only allowlist.",
  "rationale": "Owner answer (Jon Robbins, ork session 2026-12-16, AskUserQuestion): picked \"ork ai feedback\", \"slicer status\" and \"go tool cover -func\" for the allowlist.",
  "refs": [
    "S2008"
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
