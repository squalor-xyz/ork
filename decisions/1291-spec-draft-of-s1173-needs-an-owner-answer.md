---
{
  "id": 1291,
  "title": "Spec draft of S1173 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1173-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-17",
  "context": "Context: the problem in the title, an old path reported as unreadable, was already fixed by S1813, and its test passes on this checkout. A related behavior remains. Because the diff uses `--no-renames`, every line of a renamed file counts as added, so the checks can list old keys and old proposed text from a file that was only moved. The sections above cover only the regression test, which applies to options 1 and 2. Option 2 would need more Files, tests and steps, and option 3 would drop the sections.\n\nQuestion: What should S1173 still do now that S1813 fixed the unreadable old path?\nOptions:\n1. Test only: extend the rename test to cover the proposed-text and friction-event notes, with no behavior change.\n2. Detect renames: also have the shared branch scan use git rename detection, so a moved file contributes only its changed lines.\n3. Close: drop S1173 as already done by S1813.\nRecommend: 1 - it guards the two notes the feedback named that no rename test covers, without changing what the checks scan.\nDecision key: review.rename-diff-scan",
  "refs": [
    "S1173"
  ],
  "history": [
    {
      "date": "2026-12-17",
      "event": "ask"
    }
  ]
}
---
