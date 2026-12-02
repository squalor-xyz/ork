---
{
  "id": 857,
  "title": "How does the owner approve spec sections that ork drafts ahead of a wave (S863)?",
  "status": "decided",
  "key": "wave.spec-ahead-approval",
  "asked_by": "Claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "S863 has ork draft specs ahead of waves to keep a ready buffer. adj 391 (scope.spec-drafting) lets ork replace a section only after the owner approves it. Unattended spec-ahead cannot wait on per-section approval. Owner 2026-12-02 asked for spread-out spec work; standing delegation 2026-11-29 says take recommendations on routine calls.",
  "options": [
    {
      "label": "per-section",
      "summary": "ork keeps drafts pending and the owner approves each section before it applies (adj 391 as is); the buffer fills only as fast as the owner reviews"
    },
    {
      "label": "batch-review",
      "summary": "ork applies drafts that pass the read-only spec check and lists them in a drafted-not-reviewed queue the owner can review in one sitting; a slice is runnable once applied"
    },
    {
      "label": "batch-approve",
      "summary": "ork collects drafts and the owner approves them in one batch screen before any applies; runnable only after that"
    }
  ],
  "recommendation": {
    "label": "batch-review",
    "reasoning": "Matches the standing delegation and keeps the buffer full without owner time per section; the spec check is the gate and the owner keeps a review list. Supersedes adj 391 only for spec-ahead drafts."
  },
  "decision": "batch-review",
  "rationale": "Owner chose 'Batch review (Recommended)' in an interactive question, relay session 2026-12-02.",
  "refs": [
    "S863",
    "S179"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    }
  ]
}
---
