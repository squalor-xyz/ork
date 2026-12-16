---
{
  "id": 1209,
  "title": "Spec draft of S1816 needs an owner answer",
  "status": "withdrawn",
  "key": "autopilot.s1816-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Claude",
  "created": "2026-12-15",
  "decided_at": "2026-12-16",
  "context": "Question: How does the brief show the slice's current Files section when decisions are present?\nOptions:\n1. Replace in place: in the `## Slice` JSON, the brief's Files section is replaced by the main checkout's Files section (only when Owner decisions exist).\n2. Extra section: the `## Slice` JSON stays the worktree's, and a new section \"Current Files section\" prints the main checkout's Files text when it differs.\n3. Apply to worktree: ork applies the main checkout's Files text to the worktree's slice before the round, so the original Files section is gone from the worktree too.\nRecommend: 1 - the implementer then sees one Files list with no second copy to reconcile, and the change is small.\nDecision key: briefs.current-files-after-decisions",
  "rationale": "Superseded: the draft's question was settled by adj 1216, cited in the slice's spec or decided under the draft's own key. Cleanup of an old autopilot draft ask, 2026-12-16.",
  "refs": [
    "S1816"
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
