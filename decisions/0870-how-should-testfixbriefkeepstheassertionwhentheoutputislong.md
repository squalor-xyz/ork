---
{
  "id": 870,
  "title": "How should TestFixBriefKeepsTheAssertionWhenTheOutputIsLong bound the fix brief's size (S831)?",
  "status": "decided",
  "key": "tests.fix-brief-size-bound",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "S831, filed from S805's run 2026-12-01: the summed cap at internal/engine/engine_test.go:2219 grows by one term per slice that adds brief text.",
  "options": [
    {
      "label": "growth-over-baseline",
      "summary": "Compare with a baseline brief from the same run shape with a short check output, and bound only the growth by the kept tail (30000) plus two excerpt limits plus 1000 bytes"
    },
    {
      "label": "raise-cap",
      "summary": "Raise the summed cap again by the bytes the newest slices added"
    },
    {
      "label": "recompute-cap",
      "summary": "Compute the cap from the brief's sections other than the check output"
    }
  ],
  "recommendation": {
    "label": "growth-over-baseline",
    "reasoning": "The test guards that a long check output is cut, not the size of the rest of the brief; a baseline makes it stop failing each time a slice adds brief text (S805 hit 49337 against 49200 with its own change disabled), while still failing if the whole 60000-byte output is pasted."
  },
  "decision": "growth-over-baseline",
  "rationale": "Standing delegation 2026-11-29 ('just go with your best suggestions'); routine call while speccing S831, 2026-12-02",
  "refs": [
    "S831"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    }
  ]
}
---
