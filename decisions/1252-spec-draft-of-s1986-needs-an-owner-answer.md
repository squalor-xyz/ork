---
{
  "id": 1252,
  "title": "Spec draft of S1986 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1986-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "Question: Where does ork remember a draft question for a project with no adj?\nThe record must survive a daemon restart. The existing `auto-redrafted.json` is the nearest pattern.\nOptions:\n1. New state file: a separate JSON file in the daemon's state directory holding project, item and spec fingerprint\n2. Extend redrafted file: add a fingerprint field to the entries of `auto-redrafted.json`, which then serves two purposes\n3. Slicer note: put a marked note with the fingerprint on the slice, visible to the owner but added to tracking files\nRecommend: 1 - it follows the existing pattern, keeps the two records' meanings apart and writes no tracking file.\nDecision key: autopilot.draft-question-store\n\nQuestion: What counts as an answer to a remembered draft question with no adj?\nWithout adj, answers given through `ork spec draft --answer` are not stored anywhere the autopilot reads.\nOptions:\n1. Spec change only: skip until the slice's spec changes, for example when the owner applies the answered draft\n2. Owner draft too: any `ork spec draft` of the item by the owner also clears the record, so a later pass may redraft without the answers and replace the owner's unapplied draft\nRecommend: 1 - it avoids paying for a redraft that would not know the answers.\nDecision key: autopilot.draft-question-answered\n\nQuestion: Should a project with adj but file_answers off also remember the question?\nIt files nothing either, so it redrafts the same slice on every pass in the same way. The slice title names only the no-adj case.\nOptions:\n1. Both cases: remember the question whenever the pass files nothing because of no adj or file_answers off\n2. No adj only: keep to the slice title and leave file_answers off as it is\nRecommend: 1 - it is the same paid loop and the same code path.\nDecision key: autopilot.draft-question-unfiled",
  "decision": "autopilot.draft-question-store = 1, new state file. autopilot.draft-question-answered = 1, spec change only. autopilot.draft-question-unfiled = 1, both cases.",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29: \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation(s) (2026-12-16).",
  "refs": [
    "S1986"
  ],
  "history": [
    {
      "date": "2026-12-16",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "decide"
    }
  ]
}
---
