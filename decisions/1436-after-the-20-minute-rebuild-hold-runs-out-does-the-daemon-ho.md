---
{
  "id": 1436,
  "title": "After the 20-minute rebuild hold runs out, does the daemon hold again?",
  "status": "decided",
  "key": "selfhost.rebuild-hold-again",
  "asked_by": "Claude (orchestrator)",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "AskUserQuestion, ork orchestrator session 2026-12-28",
  "created": "2026-12-28",
  "decided_at": "2026-12-28",
  "context": "Extends adj 997 (time limit) and adj 1103 (what the hold covers); both stay.",
  "options": [
    {
      "label": "hold-again",
      "summary": "Hold again, 20 minutes at most each time, once no local implementer runs"
    },
    {
      "label": "pause-new",
      "summary": "After the hold runs out, start no new slices until the restart"
    },
    {
      "label": "keep",
      "summary": "Wait for a moment when no role runs"
    }
  ],
  "recommendation": {
    "label": "hold-again",
    "reasoning": "Autopilot keeps the slots full and Glimmer rounds are long, so a moment with no role may not come."
  },
  "decision": "hold-again",
  "rationale": "Jon 2026-12-28 chose 'Hold again, 20 min max (Recommended)'. Earlier the same day: '(I think a lot of the rules were based around the old models not working right)'.",
  "history": [
    {
      "date": "2026-12-28",
      "event": "ask"
    },
    {
      "date": "2026-12-28",
      "event": "decide"
    }
  ]
}
---
