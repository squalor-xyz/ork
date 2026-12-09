---
{
  "id": 869,
  "title": "How does a later role see that the implementer edited the slice's spec on its branch (S814)?",
  "status": "superseded",
  "key": "brief.spec-edits-section",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "S814, speccing 2026-12-02; S792 run ork-20261201-030042-09f208fc.",
  "options": [
    {
      "label": "edited-sections",
      "summary": "Reviewer, gate, architect and UI briefs get a 'Spec edited on this branch' section naming each slice section whose body in the worktree differs from slicer show in the project's main checkout, and saying the Slice JSON is the current text and earlier reports may describe the old text"
    },
    {
      "label": "report-only",
      "summary": "Leave it to the implementer's Spec edits list in its report"
    }
  ],
  "recommendation": {
    "label": "edited-sections",
    "reasoning": "Deterministic (two slicer show reads, no tracking-file reads), and it tells the role which text wins when an earlier attempt's report disagrees, which is what the S792 UI pass had to reconstruct by hand."
  },
  "decision": "edited-sections",
  "rationale": "Standing delegation 2026-11-29 ('just go with your best suggestions'); routine call while speccing S814, 2026-12-02",
  "superseded_by": 922,
  "refs": [
    "S814"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    },
    {
      "date": "2026-12-04",
      "event": "supersede",
      "note": "by 922"
    }
  ]
}
---
