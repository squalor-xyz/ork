---
{
  "id": 920,
  "title": "How similar must an open item's title be to be listed under Likely duplicates (S1026)?",
  "status": "decided",
  "key": "brief.title-duplicate-threshold",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "via": "interactive question, session 1783f04d",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "S1026: S973 was only under Other open items in S941's reviewer brief. Its title holds 6 of S941's 7 content words, but the Jaccard index is 0.43, below adj 653's 0.5.",
  "options": [
    {
      "label": "keep-653",
      "summary": "Jaccard 0.5 only"
    },
    {
      "label": "add-title-rule",
      "summary": "keep adj 653's Jaccard 0.5 and the Why containment (adj 562), and also list an open item whose title matches the slice's title exactly or nearly: at least 80% of the content words of the shorter title appear in the other, and at least 3 words are shared"
    }
  ],
  "recommendation": {
    "label": "add-title-rule",
    "reasoning": "Catches the S941/S973 pair (6 of 7, 86%)."
  },
  "decision": "add-title-rule",
  "rationale": "Jon answered an interactive question, session 1783f04d, 2026-12-04: chose \"Supersede: add title rule\" for S1026 (also list open items whose title matches the slice exactly or nearly, e.g. 80% of title words, at least 3).",
  "supersedes": [
    653
  ],
  "refs": [
    "S1026"
  ],
  "history": [
    {
      "date": "2026-12-04",
      "event": "ask"
    },
    {
      "date": "2026-12-04",
      "event": "decide"
    },
    {
      "date": "2026-12-04",
      "event": "supersede",
      "note": "supersedes 653"
    }
  ]
}
---
