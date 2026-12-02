---
{
  "id": 839,
  "title": "How many slices does spec draft --apply take, and what does it print for each?",
  "status": "decided",
  "key": "cli.spec-draft-apply-ids",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "S808 spec draft, 2026-12-01.",
  "options": [
    {
      "label": "several-ids,-one-result-line-e",
      "summary": "Several IDs, one result line each: `ork spec draft P ID... --apply` drafts, applies and spec-checks each slice in order, prints today's per-slice lines and then one result line (`S1: ready`); without `--apply` it still takes one ID"
    },
    {
      "label": "one-id",
      "summary": "One ID: `--apply` takes one ID as now, runs the spec check and prints one result line for it; the outer session loops over IDs itself"
    }
  ],
  "recommendation": {
    "label": "several-ids,-one-result-line-e",
    "reasoning": "the slice title says \"one line per slice\", and `.scratch/draft.sh` takes a list of IDs."
  },
  "decision": "several-ids,-one-result-line-e",
  "rationale": "Jon, session 8d711f67, 2026-12-01, AskUserQuestion 'Take recommendations (Recommended)' for S808's design questions; chose the recommendation.",
  "refs": [
    "S808"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    },
    {
      "date": "2026-12-01",
      "event": "decide"
    }
  ]
}
---
