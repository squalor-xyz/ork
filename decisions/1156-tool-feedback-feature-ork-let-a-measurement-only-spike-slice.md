---
{
  "id": 1156,
  "title": "Tool feedback (feature, ork): let a measurement-only spike slice run a named LongRunning probe through ork's out-of-sand",
  "status": "decided",
  "key": "tool-feedback.ork-f83babfe",
  "decided_by": "Jon Robbins",
  "recorded_by": "agent",
  "created": "2026-12-12",
  "decided_at": "2026-12-12",
  "context": "Proposal: let a measurement-only spike slice run a named LongRunning probe through ork's out-of-sandbox check runner, since role sandboxes deny the VSTest socket\nRole: reviewer\nRun: ork-20261210-174718-d03dbc6a\nProject: prism\nItem: S88\nEvidence: implementers hit SocketException (13) at SocketServer.Start in every round, while ork's round check ran dotnet test with 1574 passed\nRefiled 2026-12-12 from local adj 1108 (asked 2026-12-10) after an ID clash with origin.",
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
  "rationale": "Jon approved filing the tool-feedback asks with a duplicate check on 2026-12-12 (\"Yes\"). Duplicate of S1808; noted there.",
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
