---
{
  "id": 922,
  "title": "Against what is 'Spec edited on this branch' computed (S1020)?",
  "status": "decided",
  "key": "brief.spec-edits-section",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "via": "interactive question, session 1783f04d",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "S1020: S956's reviewer brief listed Why, Files, Failing tests, Implement and Check as edited, because specEditsBriefSection compares the worktree's slicer show with the main checkout's, which had moved. adj 869 decided the section itself.",
  "options": [
    {
      "label": "merge-base",
      "summary": "keep adj 869's section for reviewer, gate, architect and UI briefs, but name only the sections whose body in the worktree differs from slicer show of the slice at the branch's merge base, so only the branch's own edits count"
    },
    {
      "label": "main-checkout",
      "summary": "keep comparing with the main checkout (adj 869 as is)"
    }
  ],
  "recommendation": {
    "label": "merge-base",
    "reasoning": "Edits made on main after the branch was cut are not the implementer's."
  },
  "decision": "merge-base",
  "rationale": "Jon answered an interactive question, session 1783f04d, 2026-12-04: chose \"Supersede: use merge base\" for S1020: \"Spec edited on this branch\" is computed from section bodies the branch itself changed, against the merge base, not the main checkout.",
  "supersedes": [
    869
  ],
  "refs": [
    "S1020",
    "S814"
  ],
  "history": [
    {
      "date": "2026-12-04",
      "event": "ask"
    },
    {
      "date": "2026-12-04",
      "event": "decide"
    },
    {
      "date": "2026-12-04",
      "event": "supersede",
      "note": "supersedes 869"
    }
  ]
}
---
