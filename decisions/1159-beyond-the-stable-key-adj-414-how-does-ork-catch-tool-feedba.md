---
{
  "id": 1159,
  "title": "Beyond the stable key (adj 414), how does ork catch tool feedback that repeats in different words?",
  "status": "decided",
  "key": "feedback.dedupe-similar",
  "asked_by": "Claude",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "interactive question",
  "created": "2026-12-12",
  "decided_at": "2026-12-12",
  "context": "adj 414 dedupes by exact stable key. On 2026-12-11, 48 tool-feedback slices held about 18 distinct issues, because each rewording got a new key; 27 were retired by hand.",
  "options": [
    {
      "label": "match-at-filing",
      "summary": "before filing, match the proposal against open tool-feedback slices for the same tool by title word overlap, and add a note to the match instead of filing"
    },
    {
      "label": "consolidate",
      "summary": "a command that groups likely duplicates and proposes keepers for the owner to confirm"
    },
    {
      "label": "both",
      "summary": "match at filing time, and a consolidate command for what slips through"
    }
  ],
  "recommendation": {
    "label": "match-at-filing",
    "reasoning": "Deterministic, no model call, stops duplicates at the source."
  },
  "decision": "both",
  "rationale": "Owner decision in a Claude Code chat session, 2026-12-12; owner answered 'Both'.",
  "refs": [
    "414"
  ],
  "history": [
    {
      "date": "2026-12-12",
      "event": "ask"
    },
    {
      "date": "2026-12-12",
      "event": "decide"
    }
  ]
}
---
