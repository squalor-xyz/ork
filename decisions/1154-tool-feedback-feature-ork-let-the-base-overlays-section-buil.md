---
{
  "id": 1154,
  "title": "Tool feedback (feature, ork): let the Base overlays section build revert overlays for C# test and product files in dotne",
  "status": "decided",
  "key": "tool-feedback.ork-c74322a4",
  "decided_by": "Jon Robbins",
  "recorded_by": "agent",
  "created": "2026-12-12",
  "decided_at": "2026-12-12",
  "context": "Proposal: let the Base overlays section build revert overlays for C# test and product files in dotnet slices, or say plainly that none apply\nRole: gate\nRun: ork-20261209-165527-3302605c\nProject: prism-ui\nItem: U49\nEvidence: U49 Base overlays list only git show commands for the five .cs test files and say they cover non-test Go files only, so the gate has no revert check it can run.\nRefiled 2026-12-12 from local adj 1105 (asked 2026-12-09) after an ID clash with origin.",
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
  "rationale": "Jon approved filing the tool-feedback asks with a duplicate check on 2026-12-12 (\"Yes\"). Duplicate of S1819; noted there.",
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
