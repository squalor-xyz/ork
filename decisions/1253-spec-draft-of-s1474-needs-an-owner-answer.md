---
{
  "id": 1253,
  "title": "Spec draft of S1474 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1474-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-16",
  "context": "The sections above retry on every move outside tracking, which is option 1. Option 2 would add a rule that keeps some of those drafts without a second role round.\n\nQuestion: What should a spec draft do when a landing commit on main leaves the drafted slice and its files alone?\nOptions:\n1. Redraft once: rerun the role on the new main, as the spec check does; simple, and it costs a second role round.\n2. Keep the draft: accept it without a rerun when the slice's spec is unchanged and no new commit touches a path in the draft's Files; cheaper, but the text may rest on code that changed elsewhere.\nRecommend: 1 - it matches the spec check, and a draft also reads code outside the files it lists.\nDecision key: specs.draft-main-moved",
  "refs": [
    "S1474"
  ],
  "history": [
    {
      "date": "2026-12-16",
      "event": "ask"
    }
  ]
}
---
