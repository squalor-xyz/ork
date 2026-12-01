---
{
  "id": 836,
  "title": "What is the interface of the multi-slice, spec-checked mode?",
  "status": "decided",
  "key": "cli.spec-draft-apply-check",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "S808 spec draft, 2026-12-01.",
  "options": [
    {
      "label": "change---apply",
      "summary": "Change --apply: it takes `PROJECT ID...`, always runs the spec check, and prints one line per slice. The S729 detail lines move out of the default output."
    },
    {
      "label": "opt-in-flag",
      "summary": "Opt-in flag: a new flag (for example `--check`) on `--apply` takes `PROJECT ID...`, runs the spec check and prints one line per slice. `--apply` alone keeps the S729 output (adj 756, adj 757)."
    },
    {
      "label": "one-slice-only",
      "summary": "One slice only: `--apply` stays `PROJECT ID`, keeps the S729 lines and adds a final spec-check line. There is no per-slice summary."
    }
  ],
  "recommendation": {
    "label": "opt-in-flag",
    "reasoning": "it keeps the S729 contract and its tests, and the new behaviour is opt-in."
  },
  "decision": "opt-in-flag",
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
