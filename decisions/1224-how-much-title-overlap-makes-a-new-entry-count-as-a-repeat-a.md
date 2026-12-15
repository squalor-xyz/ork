---
{
  "id": 1224,
  "title": "How much title overlap makes a new entry count as a repeat and not get filed?",
  "status": "decided",
  "key": "feedback.match-bar",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: How much title overlap makes a new entry count as a repeat and not get filed?\nA false match now means no new slice, only a note, so the bar matters more than it did for the adj 493 note.\nOptions:\n1. jaccard-half: reuse the possible-duplicate rule, word-set Jaccard 0.5 or more\n2. near-title: use the stricter adj 920 rule, 80% of the shorter title's words and at least 3 shared\nRecommend: 1 - adj 1159 exists because rewordings slip through, and the note keeps the evidence if a match is wrong\nDecision key: feedback.match-bar",
  "decision": "jaccard-half: reuse the possible-duplicate rule, word-set Jaccard 0.5 or more",
  "rationale": "Answered in ork on 2026-12-15: How much title overlap makes a new entry count as a repeat and not get filed? (S1822)",
  "refs": [
    "S1822"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    },
    {
      "date": "2026-12-15",
      "event": "decide"
    }
  ]
}
---
