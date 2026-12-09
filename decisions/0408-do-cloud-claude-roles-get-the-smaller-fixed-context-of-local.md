---
{
  "id": 408,
  "title": "Do cloud Claude roles get the smaller fixed context of local roles?",
  "status": "decided",
  "key": "roles.cloud-fixed-context",
  "asked_by": "claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "claude",
  "via": "interactive question, session 2f4ee55a, 2026-11-17",
  "created": "2026-11-17",
  "decided_at": "2026-11-17",
  "context": "Review 2026-11-12 F4: S360 turned off six unused tools and the slash commands for claude-local only and measured 12 percent fewer first-turn input tokens.",
  "options": [
    {
      "label": "a",
      "summary": "the tool list and slash-command switch only; the UI pass keeps Skill"
    },
    {
      "label": "b",
      "summary": "the tool list and the Bash output cap"
    },
    {
      "label": "c",
      "summary": "neither"
    }
  ],
  "recommendation": {
    "label": "a",
    "reasoning": "The tool list is measured; the output cap changes what a role sees of test output."
  },
  "decision": "a",
  "rationale": "Owner chose 'Tool list only (Recommended)' in an interactive question on 2026-11-17 (session 2f4ee55a).",
  "refs": [
    "docs/review-2026-11-12-workflow.md"
  ],
  "history": [
    {
      "date": "2026-11-17",
      "event": "ask"
    },
    {
      "date": "2026-11-17",
      "event": "decide"
    }
  ]
}
---
