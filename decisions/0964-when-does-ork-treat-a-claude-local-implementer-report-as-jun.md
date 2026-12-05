---
{
  "id": 964,
  "title": "When does ork treat a claude-local implementer report as junk and fall back?",
  "status": "decided",
  "key": "roles.local-junk-report",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "options": [
    {
      "label": "over-64kb",
      "summary": "A local report over 64 KB counts as an error exit"
    },
    {
      "label": "shape",
      "summary": "Any local report refused for shape"
    }
  ],
  "recommendation": {
    "label": "over-64kb",
    "reasoning": "Real reports are 3-5 KB; the S17 junk was 380 KB."
  },
  "decision": "over-64kb",
  "rationale": "Jon chose this in the question prompt, session 1783f04d, 2026-12-05: 'Over 64 KB'.",
  "refs": [
    "S1238"
  ],
  "history": [
    {
      "date": "2026-12-04",
      "event": "ask"
    },
    {
      "date": "2026-12-04",
      "event": "decide"
    }
  ]
}
---
