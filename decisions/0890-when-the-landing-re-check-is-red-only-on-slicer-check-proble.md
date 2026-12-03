---
{
  "id": 890,
  "title": "When the landing re-check is red only on slicer check problems the base already has, what should ork do?",
  "status": "decided",
  "key": "land.base-red-tracking",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "S891's landing blocked on wrong-folder problems for S899 and S902-S907 that came from main (commit 96a3ec67), not the slice. ork may not edit tracking files (PROJECT.md:159). S910 is specced for option pause.",
  "options": [
    {
      "label": "pause",
      "summary": "Pause the landing for the owner with a base-red reason; no implementer fix round; ork retry after the owner fixes the base."
    },
    {
      "label": "land",
      "summary": "Treat base-red problems as not this slice's; record and log them, clear the re-check and fast-forward. Main stays red as it was."
    },
    {
      "label": "fix-round",
      "summary": "Keep today's behavior but name the problems as base-red in the fix brief; still spends a fix round the implementer cannot use."
    }
  ],
  "recommendation": {
    "label": "pause",
    "reasoning": "Neither the implementer nor ork can fix a base-red tracking problem; a pause names the real fix, costs no round, and a landing never fast-forwards a red tree (docs/design.md:1412-1416)."
  },
  "decision": "pause",
  "rationale": "Jon in the wave session 2026-12-02, on the dashboard's Needs you list: 'Answer all those questions for me'; the recommended option is taken.",
  "refs": [
    "S910"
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
