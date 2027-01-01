---
{
  "id": 1564,
  "title": "Spec draft of S1784 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1784-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: How does ork tell that no test checks a new list entry?\nRoutine: yes\nOptions:\n1. Drop and run: remove each added entry through an overlay, run all tests of its package, and list the entry when they still pass. It costs up to 10 extra test runs, plus one unchanged run for each package.\n2. Static label: list each added entry whose called function the slice's tests call directly, with no extra test run. It cannot tell whether a test of the outer function checks the entry.\nRecommend: 1 - it proves the gap the reviewer found, which coverage and call names cannot.\nDecision key: review.unreached-list-entry-method\n\nQuestion: Which added list entries does ork check?\nRoutine: yes\nThe draft did not read slicer-go's `check.Run`, which is outside this workspace, so its list shape is not confirmed.\nOptions:\n1. Append calls: only `x = append(x, ...)` statements whose appended values contain a call.\n2. Also literal elements: the same, plus added elements of a slice literal that call or name a function. This needs a second way to drop an entry, and a drop that leaves an import unused would go unlisted.\nRecommend: 1 - it is the smallest rule, and the dropped copy always compiles. Choose 2 if `check.Run` builds its list as a literal.\nDecision key: review.unreached-list-entry-shape",
  "decision": "review.unreached-list-entry-method: 1 - Drop and run\nreview.unreached-list-entry-shape: 1 - Append calls",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1784 needs an owner answer",
  "refs": [
    "S1784"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    },
    {
      "date": "2027-01-01",
      "event": "decide"
    }
  ]
}
---
