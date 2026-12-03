---
{
  "id": 898,
  "title": "Should Cited decisions skip a bare backticked dotted name that adj does not find (candidate.base, overlay-1-api.json), beyond the adj 861 shapes?",
  "status": "decided",
  "key": "spec.cited-key-bare-names",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-03",
  "decided_at": "2026-12-03",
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
  "decision": "keep",
  "rationale": "Jon answered an interactive question, session 1783f04d, 2026-12-03: chose 'Yes, both (Recommended)' (file 894, keep 898)",
  "refs": [
    "S927",
    "adj 861"
  ],
  "history": [
    {
      "date": "2026-12-03",
      "event": "ask"
    },
    {
      "date": "2026-12-03",
      "event": "decide"
    }
  ]
}
---
