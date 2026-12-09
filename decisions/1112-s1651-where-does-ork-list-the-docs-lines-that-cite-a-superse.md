---
{
  "id": 1112,
  "title": "S1651: where does ork list the docs lines that cite a superseded decision or its slices, and how does it find them?",
  "status": "decided",
  "key": "roles.superseded-citations",
  "asked_by": "Claude (spec-ahead)",
  "decided_by": "Jon Robbins",
  "via": "interactive question in the ork wave session, 2026-12-09",
  "created": "2026-12-09",
  "decided_at": "2026-12-09",
  "context": "Tool feedback from the S1638 run (S1651): S1638 replaced adj 797 and adj 798 (S777's build-first timing), but docs/guide.md still cited S777's timing outside the rows the spec named. A deterministic list would find such sentences. Today only the spec draft and spec check briefs have a Cited decisions section (the status of each adj key a spec cites), and ork api spec prints the same; the implementer and reviewer briefs have none. At spec time a record the slice replaces is often still decided (the supersede is recorded just before the run), so the list is reliable only at run time. Proposed finder: for each adj record the spec cites (by ID or key) whose status is superseded, take its ID and the slice IDs in its Refs, and list each docs/*.md line that cites any of them (adj N or SNNN as a whole word), as path:line, capped.",
  "options": [
    {
      "label": "run-briefs",
      "summary": "a Superseded citations section in the implementer and reviewer briefs (cap 40 lines), built at brief time"
    },
    {
      "label": "api-spec",
      "summary": "a section in ork api spec output only; roles run it when they choose"
    },
    {
      "label": "both",
      "summary": "the brief section and the ork api spec section"
    }
  ],
  "recommendation": {
    "label": "run-briefs",
    "reasoning": "The implementer fixes the stale lines and the reviewer checks them without an extra call; at brief time the supersede is already recorded."
  },
  "decision": "run-briefs",
  "rationale": "Jon chose 'Role briefs (Recommended)' for S1651 on 2026-12-09.",
  "refs": [
    "S1651"
  ],
  "history": [
    {
      "date": "2026-12-09",
      "event": "ask"
    },
    {
      "date": "2026-12-09",
      "event": "decide"
    }
  ]
}
---
