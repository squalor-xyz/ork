---
{
  "id": 1434,
  "title": "Which slices fit a local implementer now that Glimmer 1.5 is the local model?",
  "status": "decided",
  "key": "roles.local-fit",
  "asked_by": "Claude (orchestrator)",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "AskUserQuestion, ork orchestrator session 2026-12-28",
  "created": "2026-12-28",
  "decided_at": "2026-12-28",
  "context": "S1933 (Jon 2026-12-15) kept 10 of the 12 open size S slices with a file list away from the local model. Size M stays out: 2 of 6 first attempts passed the landed tests (adj 1413).",
  "options": [
    {
      "label": "drop-both",
      "summary": "Drop the 3-path limit and the engine and daemon exclusion; keep size S"
    },
    {
      "label": "wait",
      "summary": "Decide after S1475 and S2171 land"
    },
    {
      "label": "drop-folder",
      "summary": "Allow engine and daemon paths, keep the 3-path limit"
    }
  ],
  "recommendation": {
    "label": "drop-both",
    "reasoning": "S1933's limits came from a qwen3.6 run (S1898). Glimmer landed S2174 (7 files, engine), and S1475 (9 files) passed code review."
  },
  "decision": "drop-both",
  "rationale": "Jon 2026-12-28 chose 'Drop both, keep S (Recommended)'. Earlier the same day: '(I think a lot of the rules were based around the old models not working right)'.",
  "narrowed_by": [
    {
      "id": 1475,
      "scope": "a size M slice is slivered for the local model instead of going whole to a cloud row; the rule still says which slices a local run takes whole"
    }
  ],
  "history": [
    {
      "date": "2026-12-28",
      "event": "ask"
    },
    {
      "date": "2026-12-28",
      "event": "decide"
    },
    {
      "date": "2026-12-30",
      "event": "narrow",
      "note": "by 1475: a size M slice is slivered for the local model instead of going whole to a cloud row; the rule still says which slices a local run takes whole"
    }
  ]
}
---
