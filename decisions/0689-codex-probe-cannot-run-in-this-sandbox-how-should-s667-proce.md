---
{
  "id": 689,
  "title": "Codex probe cannot run in this sandbox; how should S667 proceed for codex?",
  "status": "decided",
  "key": "ui.renders-dir-grant-codex-probe",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "Question: Codex probe cannot run in this sandbox; how should S667 proceed for codex?\nOptions:\n1. Land claude-local now, split codex: S667 lands the claude-local part and codex gets a follow-up slice where an agent that may run `codex` does the probe.\n2. Re-run S667 with codex allowed: add `codex` command forms to the implementer sandbox and re-run for steps 7-8.\n3. Drop codex from S667: close codex as unsupported, keep the gate.\nRecommend: 1 - claude-local is complete and green; the codex work needs the binary, which this role cannot run.\nDecision key: ui.renders-dir-grant-codex-probe",
  "decision": "Land claude-local now, split codex: S667 lands the claude-local part; codex keeps the vendor gate and gets a follow-up slice where an agent with codex command forms allowed does the probe (Jon chose 'Land claude-local, split codex', session 8d711f67, 2026-11-29)",
  "rationale": "Answered in ork on 2026-11-29: Codex probe cannot run in this sandbox; how should S667 proceed for codex?",
  "refs": [
    "S667"
  ],
  "history": [
    {
      "date": "2026-11-29",
      "event": "ask"
    },
    {
      "date": "2026-11-29",
      "event": "decide"
    }
  ]
}
---
