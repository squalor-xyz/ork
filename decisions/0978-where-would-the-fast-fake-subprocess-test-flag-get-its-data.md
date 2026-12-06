---
{
  "id": 978,
  "title": "Where would the fast fake-subprocess test flag get its data?",
  "status": "decided",
  "key": "overlays.fast-fake-subprocess-test",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "Claude Code session afe4be19, AskUserQuestion, 2026-12-06 ~09:10 ET",
  "created": "2026-12-05",
  "decided_at": "2026-12-06",
  "options": [
    {
      "label": "gate-timing",
      "summary": "gate parses go test -v timings and greps the test for exec of a fake"
    },
    {
      "label": "drop",
      "summary": "retire the slice"
    }
  ],
  "recommendation": {
    "label": "gate-timing",
    "reasoning": "Base overlays are static and reach only the gate; timing needs the gate's test run."
  },
  "decision": "gate-timing",
  "rationale": "Jon chose 'gate-timing' for adj 978 in the AskUserQuestion batch of 2026-12-06.",
  "refs": [
    "S1270"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    },
    {
      "date": "2026-12-06",
      "event": "decide"
    }
  ]
}
---
