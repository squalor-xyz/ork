---
{
  "id": 1364,
  "title": "Spec draft of S1346 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1346-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "AskUserQuestion, 2026-12-20 session",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: How deep do the reviewer's `ls` entries for the reference copies go?\nOptions:\n1. Every directory: one exact `ls` entry for each real directory under the refs dir at any depth.\n2. Depth limit: entries down to a fixed depth, such as 3 levels, so the allowlist stays bounded on a large tree.\n3. Brief only: no new entries; the brief lists the directories (not only files) of the refs dir, beyond the 60-file cap, and `ls` stays at one level.\nRecommend: 1 - it fixes both S1382 and S1373 with the existing exact-entry mechanism. The allowlist grows only with the number of staged directories.\nDecision key: launch.refs-listing-depth",
  "decision": "1 every directory",
  "rationale": "Jon chose 'Every directory (Recommended)' on 2026-12-20.",
  "refs": [
    "S1346"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    }
  ]
}
---
