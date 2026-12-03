---
{
  "id": 898,
  "title": "Should Cited decisions skip a bare backticked dotted name that adj does not find (candidate.base, overlay-1-api.json), beyond the adj 861 shapes?",
  "status": "open",
  "key": "spec.cited-key-bare-names",
  "created": "2026-12-03",
  "context": "S927 tool feedback from the S900 spec check: Cited decisions listed overlay-1-api.json, test.name and candidate.base as not found.",
  "options": [
    {
      "label": "keep",
      "summary": "list it as not found, as adj 861 decided"
    },
    {
      "label": "skip-unfound-bare",
      "summary": "drop a not-found bare backticked name with no adj or decision phrase before it"
    }
  ],
  "recommendation": {
    "label": "keep",
    "reasoning": "adj 861 (spec.cited-key-shape) decided shape-and-wire-list; skipping would widen it, and S927 already removes the quoted insertion-point and Go index cases."
  },
  "refs": [
    "S927",
    "adj 861"
  ],
  "history": [
    {
      "date": "2026-12-03",
      "event": "ask"
    }
  ]
}
---
