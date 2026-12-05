---
{
  "id": 978,
  "title": "Where would the fast fake-subprocess test flag get its data?",
  "status": "open",
  "key": "overlays.fast-fake-subprocess-test",
  "asked_by": "claude",
  "created": "2026-12-05",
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
  "refs": [
    "S1270"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    }
  ]
}
---
