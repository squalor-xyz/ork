---
{
  "id": 980,
  "title": "How does ork judge a Check line that says its command exits 1 or exits nonzero?",
  "status": "decided",
  "key": "checks.expected-exit",
  "tags": [
    "checks"
  ],
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude (orchestrator)",
  "via": "interactive question, session 1783f04d",
  "created": "2026-12-05",
  "decided_at": "2026-12-05",
  "context": "2026-12-05: run ork-20261205-120855-4054fcc5 (S1309) marked red the Check line \"rg -U -n '\\*Proposed\\s+\\(S993\\):\\*' docs/design.md exits 1 (no match)\" when rg exited 1, as the line expects. ork judges a row ok only on exit 0 (internal/engine/states.go, runSliceChecks), except lines worded 'prints nothing' and the like (adj 468). Owner filed S1315 to honor the stated exit.",
  "options": [
    {
      "label": "honor-stated-exit",
      "summary": "a backticked command followed directly by 'exits N' or 'exits nonzero'/'exits non-zero' (any case) is ok only on that exit (nonzero: any code but 0); a timeout is never ok; an && chain and a 'prints nothing' line keep their rules; text elsewhere in the entry does not count"
    },
    {
      "label": "no-match-only",
      "summary": "read 'exits 1' as the adj 468 rule (empty output, exit 1 from rg, grep or git grep); other commands still need exit 0"
    },
    {
      "label": "strict",
      "summary": "keep exit 0 for every non-empty-output line; spec authors write absence checks with 'prints nothing'"
    }
  ],
  "recommendation": {
    "label": "honor-stated-exit",
    "reasoning": "The line already says what exit it expects; binding the words to the text right after the backticks keeps prose elsewhere in an entry (such as 'ork run exits 1 when held') from changing a row's verdict."
  },
  "decision": "honor-stated-exit",
  "rationale": "Owner chose 'Honor stated exit (Recommended)' on 2026-12-05 08:30 ET.",
  "refs": [
    "S1315"
  ],
  "history": [
    {
      "date": "2026-12-05",
      "event": "ask"
    },
    {
      "date": "2026-12-05",
      "event": "decide"
    }
  ]
}
---
