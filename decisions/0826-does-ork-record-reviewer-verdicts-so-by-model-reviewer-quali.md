---
{
  "id": 826,
  "title": "Does ork record reviewer verdicts so by-model reviewer quality can be measured?",
  "status": "decided",
  "key": "stats.report-verdicts",
  "tags": [
    "stats"
  ],
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "S839 spec, 2026-12-01. Gate verdicts are already recorded: ork passes --verdict on the gate's done step (internal/slicercli/write.go:189, relay v11) and slicer counted 388 of 397 gates with a verdict on 2026-12-01. They are missing only from ork status --json, which the snapshot script read. Reviewer reports have no PASS/FAIL (internal/engine/report.go:91: Verdict is gate-only) and slicer refuses --verdict on a non-gate step (bad_run_field, ../slicer/docs/agents.md:614).",
  "options": [
    {
      "label": "gate-only",
      "summary": "report gate PASS/FAIL per gate model from the ledger; reviewer quality stays unmeasured; nothing new recorded"
    },
    {
      "label": "reviewer-proxy",
      "summary": "gate-only, plus count a reviewer round as sent-back when an implementer fix round follows it in the same run; labelled by proxy, as slicer labels gate FAILs"
    },
    {
      "label": "record-reviewer",
      "summary": "ork classifies each reviewer report (fix findings or none) and records it as a verdict; needs slicer to accept --verdict on reviewer steps and a relay contract change"
    }
  ],
  "recommendation": {
    "label": "reviewer-proxy",
    "reasoning": "Uses data already recorded and needs no contract change; the label keeps the proxy honest."
  },
  "decision": "reviewer-proxy",
  "rationale": "Jon, session 8d711f67, 2026-12-01, AskUserQuestion 'Accept all (Recommended)' for adj 825-832; chose the recommendation.",
  "refs": [
    "S839"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    },
    {
      "date": "2026-12-01",
      "event": "decide"
    }
  ]
}
---
