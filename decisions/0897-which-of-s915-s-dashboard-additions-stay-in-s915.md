---
{
  "id": 897,
  "title": "Which of S915's dashboard additions stay in S915?",
  "status": "decided",
  "key": "stats.report-s915-scope",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-03",
  "decided_at": "2026-12-03",
  "context": "S915's title lists seven row kinds; some overlap S892's live rows.",
  "options": [
    {
      "label": "split-live",
      "summary": "S915 keeps open target-release slices by state, outage windows, fallback share, local trial and snapshot age; stuck runs and the needs-you split (decisions, slices, tool feedback) go to S892 with its live rows (adj 882); launch failures are dropped (their only source is the orchestrator's .scratch run logs)."
    },
    {
      "label": "all-in-s915",
      "summary": "S915 adds every row, including stuck and needs-you groups, and a new ork record of failed launches; size L."
    },
    {
      "label": "split-and-file-launch",
      "summary": "as split-live, and file a new slice for ork to record failed launches so a later report can count them."
    }
  ],
  "recommendation": {
    "label": "split-live",
    "reasoning": "adj 882 gave S892 the running-now rows (active runs, needs-you, vendors out); stuck is a wait state of an active run. ork has no launch-failure record today (no match for launch_fail in internal/), so that row needs a new component."
  },
  "decision": "split-live",
  "rationale": "Jon answered an interactive question, session 1783f04d, 2026-12-03: chose 'Split, live to S892 (Recommended)'",
  "refs": [
    "S915",
    "S892"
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
