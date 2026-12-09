---
{
  "id": 905,
  "title": "What does ork do with an Owner needed body that is not none and has no Question: block?",
  "status": "decided",
  "key": "report.owner-free-text",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-03",
  "decided_at": "2026-12-03",
  "context": "S955 (2026-12-03): a grok-local implementer wrote 'none' plus extra lines under Owner needed; CheckReport kept the body as a free-text owner question (rep.Question, TestOwnerNeededFreeTextWithRecommendBulletsIsNotAQuestion) and the run paused for the owner three times. S955 removes known report lines, fences and none variants before the none test; this asks about the bodies left over. Free text is a legitimate owner question today (adj 168 keeps free-text answers; adj 163 turns a malformed [owner blocker] into a free-text question). The automatic shape retry (S275, S287) already runs once per role and round.",
  "options": [
    {
      "label": "keep",
      "summary": "an unstructured body stays a free-text owner question and pauses the run (today)",
      "tradeoffs": "no change; a model that adds prose under Owner needed still stalls the run until the owner answers"
    },
    {
      "label": "retry-first",
      "summary": "an unstructured body is a shape error on the first attempt, so the automatic shape retry asks the role for a Question:/Options:/Recommend: block or none; if the retry is still unstructured, ork pauses with it as a free-text owner question",
      "tradeoffs": "one extra role attempt for a real free-text question; needs the retry brief to say which; never loses a question"
    },
    {
      "label": "always-shape",
      "summary": "an unstructured body is always a shape error; only a structured block or none is accepted",
      "tradeoffs": "strictest; a role that cannot shape its question reaches a capped shape pause, and the owner reads it with ork show"
    }
  ],
  "recommendation": {
    "label": "retry-first",
    "reasoning": "Stops most stray-prose pauses with the existing retry, and a real free-text question still reaches the owner after one retry."
  },
  "decision": "retry-first",
  "rationale": "Standing delegation (Jon, session 1783f04d, 2026-12-03: routine calls take the recommendation; and 'make the code that reads and parses those more robust for format differences'): took the recommendation",
  "refs": [
    "S955"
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
