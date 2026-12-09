---
{
  "id": 1099,
  "title": "For a claude-local or codex-local fix round, should ork send the first tagged [fix] item ahead of untagged prose?",
  "status": "decided",
  "key": "roles.local-fix-rounds-first",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-08",
  "decided_at": "2026-12-08",
  "context": "Question: For a claude-local or codex-local fix round, should ork send the first tagged [fix] item ahead of untagged prose?\nOptions:\n1. keep-spec: send FixItems[0] as the slice says, even when it is untagged prose\n2. prefer-tagged: send the first tagged [fix] item when there is one; use untagged items only when no item is tagged\nRecommend: 2 - an intro line like \"Most severe first.\" would otherwise use up the local implementer's rounds with nothing to fix\nDecision key: roles.local-fix-rounds-first",
  "decision": "2 (prefer-tagged): routine recommendation taken by the orchestrator session, not an owner decision",
  "rationale": "Answered in ork on 2026-12-09: For a claude-local or codex-local fix round, should ork send the first tagged [fix] item ahead of untagged prose?",
  "refs": [
    "S1226"
  ],
  "history": [
    {
      "date": "2026-12-08",
      "event": "ask"
    },
    {
      "date": "2026-12-08",
      "event": "decide"
    }
  ]
}
---
