---
{
  "id": 1221,
  "title": "Spec draft of S1822 needs an owner answer",
  "status": "withdrawn",
  "key": "autopilot.s1822-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Claude",
  "created": "2026-12-15",
  "decided_at": "2026-12-16",
  "context": "Question: How similar must two titles be to count as the same tool feedback?\nA false match files no slice; the proposal survives only as a note on the matched slice.\nOptions:\n1. jaccard-half: word-set Jaccard at or above 0.5, the rule the \"possible duplicate of\" note already uses (`nearDuplicateMin`)\n2. containment: at least 80 percent of the shorter title's words and at least 3 shared (`titleNearlyMatches`)\n3. either: a match under either rule, which catches more rewordings and risks more false matches\nRecommend: 1 - it already has tests on measured duplicate pairs, and the note keeps the full proposal if a match is wrong\nDecision key: feedback.match-rule\n\nQuestion: Does the match also cover feature entries, which are asked in adj rather than filed?\nOptions:\n1. before-ask: a feature entry that matches an open slice is noted there and not asked\n2. at-filing: feature entries are asked as today; when one is decided file, ork matches before it files\n3. safe-only: only friction and deterministic-check entries match\nRecommend: 2 - you still see every feature request, and no filing path creates a duplicate\nDecision key: feedback.match-features\n\nQuestion: How should ork show an entry that was noted on an existing slice instead of filed?\nOptions:\n1. noted: a new matched field, so ork show and ork feedback say \"noted on ID\"\n2. reuse: no new field; it reads like an exact repeat (\"filed as ID\", \"ID is already filed\")\nRecommend: 1 - \"filed\" would hide that the wording matched another slice, so a false match would be hard to spot\nDecision key: ui.feedback-match",
  "rationale": "Superseded: the draft's question was settled by adj 1224 and 1225, cited in the slice's spec or decided under the draft's own key. Cleanup of an old autopilot draft ask, 2026-12-16.",
  "refs": [
    "S1822"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "withdraw"
    }
  ]
}
---
