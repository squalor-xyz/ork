---
{
  "id": 1149,
  "title": "Should the diff flag `-X` (`--exclude-from`) join the reviewer's glob flag table?",
  "status": "decided",
  "key": "roles.glob-grant-diff-flags",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-11",
  "decided_at": "2026-12-11",
  "context": "Question: Should the diff flag `-X` (`--exclude-from`) join the reviewer's glob flag table?\nOptions:\n1. ADD: list `-X` and `--exclude-from` in globFlagRisks and in the ReviewerRefsCompare comment and the design paragraph\n2. KEEP: list only `--from-file` and `--to-file`, as the slice's Implement step 2 says\nRecommend: 1 - GNU diff's `-X FILE` reads a named file outside the grant, the same risk the table records for `--from-file`; this is general knowledge, not checked in this sandbox, so please confirm against diff's man page\nDecision key: roles.glob-grant-diff-flags",
  "decision": "1",
  "rationale": "Answered in ork on 2026-12-12: Should the diff flag `-X` (`--exclude-from`) join the reviewer's glob flag table?",
  "refs": [
    "S1243"
  ],
  "history": [
    {
      "date": "2026-12-11",
      "event": "ask"
    },
    {
      "date": "2026-12-11",
      "event": "decide"
    }
  ]
}
---
