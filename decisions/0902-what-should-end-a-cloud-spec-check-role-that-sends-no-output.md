---
{
  "id": 902,
  "title": "What should end a cloud spec-check role that sends no output?",
  "status": "decided",
  "key": "specs.hung-spec-check",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-03",
  "decided_at": "2026-12-03",
  "context": "A cloud spec check has no watchdog (internal/engine/speccheck.go runSpecRole); only local spec checks get the 90-minute limit. Engine-run cloud roles are killed after 30 silent minutes (S182, owner 2026-10-29) and pause for the owner without fallback. On 2026-12-02 grok spec checks of S799, S766 and S839 ran 20 to 40 minutes with no result.",
  "options": [
    {
      "label": "watch-30-fallback",
      "summary": "Apply the fixed 30-minute silence limit to cloud spec checks; on expiry end the round as an error and run the next lineup row (no vendor marked out)",
      "tradeoffs": "Reuses the owner-fixed limit and the existing fallback path; a stuck check still costs up to 30 minutes"
    },
    {
      "label": "watch-30-fail",
      "summary": "Apply the 30-minute limit; on expiry fail the check with the hung reason and no fallback, as engine runs do",
      "tradeoffs": "Same as runs; the owner must rerun the check by hand and may hit the same vendor again"
    },
    {
      "label": "watch-10-fallback",
      "summary": "A shorter 10-minute silence limit for spec checks only, then fall back to the next row",
      "tradeoffs": "Faster recovery; adds a second fixed limit, and a slow but healthy check that is silent for 10 minutes would be ended"
    }
  ],
  "recommendation": {
    "label": "watch-30-fallback",
    "reasoning": "A spec check has no pause or retry state, so fallback is the only automatic recovery; keeping the one owner-fixed 30-minute limit avoids a new constant."
  },
  "decision": "watch-30-fallback",
  "rationale": "Standing delegation (Jon, session 1783f04d, 2026-12-03: 'ask me any questions that warrant it, given my delegation guideline'; routine calls take the recommendation): took the recommendation",
  "refs": [
    "S934"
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
