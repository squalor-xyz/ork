---
{
  "id": 863,
  "title": "What intro does ork api spec print above its Cited decisions lines?",
  "status": "decided",
  "key": "api.spec-intro",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "S835: the gate on S805 found ork api spec prints the brief section text (internal/engine/citeddecisions.go:206-211).",
  "options": [
    {
      "label": "own-intro",
      "summary": "SpecText prints its own one-line intro, 'Each line is an adj key or record this slice cites and its status when this command ran.', and no advisory sentence; Check incomplete lines stay"
    },
    {
      "label": "brief-intro",
      "summary": "Keep the brief's intro and advisory sentence"
    }
  ],
  "recommendation": {
    "label": "own-intro",
    "reasoning": "The brief's intro points at a Slice JSON above and calls the check advisory; neither applies to a command that prints the slice itself."
  },
  "decision": "own-intro",
  "rationale": "Standing delegation 2026-11-29 (\"just go with your best suggestions\"); routine call while speccing S835, 2026-12-02",
  "refs": [
    "S835"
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
