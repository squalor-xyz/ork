---
{
  "id": 1417,
  "title": "Which event ends the \"time to first event\" measurement?",
  "status": "open",
  "key": "metrics.local-first-event",
  "created": "2026-12-27",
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
  "refs": [
    "S2136"
  ],
  "history": [
    {
      "date": "2026-12-27",
      "event": "ask"
    }
  ]
}
---
