---
{
  "id": 1448,
  "title": "How does a spec tell the check which role it adds and to which brief sentence?",
  "status": "decided",
  "key": "speccheck.added-role-marker",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-28",
  "decided_at": "2026-12-28",
  "context": "Question: How does a spec tell the check which role it adds and to which brief sentence?\nOptions:\n1. Marker line: an `Added roles:` line in Implement with backticked role constants and a double-quoted fragment of the sentence; the spec-draft prompt asks for it.\n2. Infer from the text: take every Role constant named in Implement when Files lists `internal/engine/brief.go`, and list all their false rows; no new line, but no sentence match and a much noisier list.\n3. Prompt only: the spec-draft prompt requires the draft to find and name these rows by hand, with no code check, so most of this spec is dropped.\nRecommend: 1 - it is deterministic, matches the sentence as the title asks, and follows the `Edited symbols:` marker (adj 1388).\nDecision key: speccheck.added-role-marker",
  "decision": "Marker line: an `Added roles:` line in Implement with backticked role constants and a double-quoted fragment of the sentence; the spec-draft prompt asks for it.",
  "rationale": "Answered in ork on 2026-12-28: How does a spec tell the check which role it adds and to which brief sentence? (S1461)",
  "refs": [
    "S1461"
  ],
  "history": [
    {
      "date": "2026-12-28",
      "event": "ask"
    },
    {
      "date": "2026-12-28",
      "event": "decide"
    }
  ]
}
---
