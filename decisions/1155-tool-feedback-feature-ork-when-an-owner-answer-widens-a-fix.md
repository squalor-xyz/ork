---
{
  "id": 1155,
  "title": "Tool feedback (feature, ork): when an owner answer widens a fix round, carry the base test count into the brief so the i",
  "status": "decided",
  "key": "tool-feedback.ork-ab014dea",
  "decided_by": "Jon Robbins",
  "recorded_by": "agent",
  "created": "2026-12-12",
  "decided_at": "2026-12-12",
  "context": "Proposal: when an owner answer widens a fix round, carry the base test count into the brief so the implementer need not rerun the baseline\nRole: reviewer\nRun: ork-20261210-172833-b040635c\nProject: prism\nItem: S90\nEvidence: the baseline is needed for step 10, and the implementer's sandbox blocked VSTest in round 1\nRefiled 2026-12-12 from local adj 1107 (asked 2026-12-10) after an ID clash with origin.",
  "options": [
    {
      "label": "file",
      "summary": "ork files it as a slice in ork"
    },
    {
      "label": "drop",
      "summary": "not acted on"
    }
  ],
  "recommendation": {
    "label": "file",
    "reasoning": "A role proposed it; code cannot judge its cost."
  },
  "decision": "file",
  "rationale": "Jon approved filing the tool-feedback asks with a duplicate check on 2026-12-12 (\"Yes\"). Filed as S1858.",
  "history": [
    {
      "date": "2026-12-12",
      "event": "ask"
    },
    {
      "date": "2026-12-12",
      "event": "decide"
    }
  ]
}
---
