---
{
  "id": 1484,
  "title": "Which model and effort runs each relay role?",
  "status": "decided",
  "key": "roles.lineup-by-size",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "chat, ork orchestrator session 2026-12-30",
  "created": "2026-12-30",
  "decided_at": "2026-12-30",
  "decision": "Implementer: S and M pieces Glimmer low, then haiku high, then sonnet high; L or effort 3 sonnet high, then opus medium; last resort gpt-6.1-terra high. Reviewer: S gpt-6.2-sol medium (trial), then opus medium; M, L and effort 3 opus medium. UI pass: S and M sonnet medium (trial, about 10 slices), then opus medium; L or effort 3 opus medium. Final gate: S sonnet low, then opus low, once the Codex review trial starts; otherwise gpt-6.2-sol medium, then opus low. Spec check and drafts: sonnet medium. Architect: L opus high. Haiku as spec checker and sonnet as M reviewer are later trials, one or two trials at a time: the haiku spec check waits until code applies option answers, the sonnet M review until about 10 split M slices have landed. No role uses Astra",
  "rationale": "Jon, 2026-12-30, in chat, answered 'yes' to: Should I apply the role table with those three changes, file the ork and slicer slices it needs, and make decision changes 2-5: end the whole-M trial, apply option answers in code, file only repeated tool feedback, and allow a counted trial of splitting L and effort 3 slices?",
  "narrows": [
    1476,
    819
  ],
  "history": [
    {
      "date": "2026-12-30",
      "event": "ask"
    },
    {
      "date": "2026-12-30",
      "event": "decide"
    },
    {
      "date": "2026-12-30",
      "event": "narrow",
      "note": "narrows 1476"
    },
    {
      "date": "2026-12-30",
      "event": "narrow",
      "note": "narrows 819"
    }
  ]
}
---
