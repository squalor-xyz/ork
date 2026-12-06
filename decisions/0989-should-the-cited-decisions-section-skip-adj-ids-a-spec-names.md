---
{
  "id": 989,
  "title": "Should the Cited decisions section skip adj ids a spec names only as test fixture text?",
  "status": "decided",
  "key": "spec.cited-fixture-ids",
  "asked_by": "Claude (spec-ahead)",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-06 ~09:10 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-06",
  "context": "S1061: S1043's Failing tests add fake adj show routes for id 46 and id 47 and a diff line written as `+*proposed* (adj 46)`; the spec draft and spec check Cited decisions section (internal/engine/citeddecisions.go, decisionIDs over every section) listed the real records adj 46 run.budgets and adj 47 testing.strategy. The harness fakes those ids and never reads the real store. Any fix must decide which text counts as a citation.",
  "options": [
    {
      "label": "backticked-ids",
      "summary": "Skip an adj N id that appears only inside backticked spans of the slice; keys keep today's rule",
      "tradeoffs": "Small change in decisionIDs callers; fixes the S1043 case; a real id cited only inside backticks (rare, ids are written as plain adj N) drops out of the section"
    },
    {
      "label": "failing-tests",
      "summary": "Skip ids and keys that appear only in the Failing tests section",
      "tradeoffs": "Covers fixture keys too; a Failing tests line that really cites a decided record (for example a test that pins adj 980's rule) is no longer listed"
    },
    {
      "label": "drop",
      "summary": "Retire S1061; the extra Cited decisions lines are advisory noise the role can ignore",
      "tradeoffs": "No code; the spec check keeps reading unrelated records and may flag them"
    }
  ],
  "recommendation": {
    "label": "backticked-ids",
    "reasoning": "Fixture text is code and lives in backticks, while real citations use plain adj N; it is deterministic and keeps Failing tests citations."
  },
  "decision": "backticked-ids",
  "rationale": "Jon chose 'backticked-ids' for adj 989 in the AskUserQuestion batch of 2026-12-06.",
  "refs": [
    "S1061"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    },
    {
      "date": "2026-12-06",
      "event": "decide"
    }
  ]
}
---
