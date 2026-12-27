---
{
  "id": 1417,
  "title": "Which event ends the \"time to first event\" measurement?",
  "status": "decided",
  "key": "metrics.local-first-event",
  "decided_by": "Jon",
  "created": "2026-12-27",
  "decided_at": "2026-12-27",
  "context": "Question: Which event ends the \"time to first event\" measurement?\nThe first vendor event is a startup message (codex `thread.started`, claude init), sent before the model produces anything. As written, the time mostly measures CLI startup, and prompt processing falls into the output tok/s window. R1 of the review says \"time to first token\".\nOptions:\n1. any-event: as written, the first vendor event of any kind\n2. model-output: the first event carrying model output (claude text or message usage, codex first `item.*` event), with tok/s measured from it\nRecommend: 2 - it shows prompt processing delay; codex reports whole items, so its value and tok/s stay approximate\nDecision key: metrics.local-first-event",
  "options": [
    {
      "label": "any-event",
      "summary": "as written, the first vendor event of any kind"
    },
    {
      "label": "model-output",
      "summary": "the first event carrying model output (claude text or message usage, codex first `item.*` event), with tok/s measured from it"
    }
  ],
  "recommendation": {
    "label": "model-output",
    "reasoning": "it shows prompt processing delay; codex reports whole items, so its value and tok/s stay approximate"
  },
  "decision": "model-output",
  "rationale": "It shows the prompt processing delay instead of CLI startup time. Recommendation taken by the orchestrator under Jon's standing delegation, session of 2026-12-27.",
  "refs": [
    "S2136"
  ],
  "history": [
    {
      "date": "2026-12-27",
      "event": "ask"
    },
    {
      "date": "2026-12-27",
      "event": "decide"
    }
  ]
}
---
