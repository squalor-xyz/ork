---
{
  "id": 731,
  "title": "Where does the S698 fix go: the cache, or the test?",
  "status": "decided",
  "key": "cache.notice-order",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "TestSubscriberGetsANoticeOnlyWhenAPartChanges flakes again after S544; a Get fast path can return before its notice is sent.",
  "options": [
    {
      "label": "cache",
      "summary": "extend S544's ordering to the Get fast path in internal/cache/cache.go"
    },
    {
      "label": "test-only",
      "summary": "the test waits for every part's read before subscribing"
    },
    {
      "label": "both",
      "summary": "cache fix plus a stricter test wait"
    }
  ],
  "recommendation": {
    "label": "cache",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "cache",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S698"
  ],
  "history": [
    {
      "date": "2026-11-29",
      "event": "ask"
    },
    {
      "date": "2026-11-29",
      "event": "decide"
    }
  ]
}
---
