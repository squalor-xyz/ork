---
{
  "id": 1598,
  "title": "Should the new `rg` denial also apply to cloud Claude write roles?",
  "status": "open",
  "key": "roles.rg-deny-scope",
  "created": "2027-01-01",
  "context": "Question: Should the new `rg` denial also apply to cloud Claude write roles?\nOptions:\n1. all-hooked: deny ungranted `rg` for claude-local and cloud claude roles, as the spec is written; this adds one more rule to the paths-only cloud hook of adj 497\n2. local-only: deny only on claude-local; cloud `rg` calls stay deferred to the CLI, so the `PathsOnly` test cases expect defer and the docs and comment steps drop the cloud wording\nRecommend: 1 - the reported \"This command requires approval\" text is not in ork's `internal/` code, so a local-only rule may miss the reported case (which vendor ran it is unverified), and adj 1470 chose local and cloud writers for the similar Grep guard\nDecision key: roles.rg-deny-scope",
  "options": [
    {
      "label": "all-hooked",
      "summary": "deny ungranted `rg` for claude-local and cloud claude roles, as the spec is written; this adds one more rule to the paths-only cloud hook of adj 497"
    },
    {
      "label": "local-only",
      "summary": "deny only on claude-local; cloud `rg` calls stay deferred to the CLI, so the `PathsOnly` test cases expect defer and the docs and comment steps drop the cloud wording"
    }
  ],
  "recommendation": {
    "label": "all-hooked",
    "reasoning": "the reported \"This command requires approval\" text is not in ork's `internal/` code, so a local-only rule may miss the reported case (which vendor ran it is unverified), and adj 1470 chose local and cloud writers for the similar Grep guard"
  },
  "refs": [
    "S1847"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
