---
{
  "id": 1178,
  "title": "Where does the hidden-lines marker go when the card leaves no spare row, as in approval-card-unrendered at 80x24?",
  "status": "decided",
  "key": "tui.pane-hidden-steps-row",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-14",
  "decided_at": "2026-12-14",
  "context": "Question: Where does the hidden-lines marker go when the card leaves no spare row, as in approval-card-unrendered at 80x24?\nOptions:\n1. header: with no spare row, append `+N step lines hidden` (dim) to the `Run ...` header line; no card line is lost\n2. make-room: drop one more card line by the existing priority order to free a row; in this fixture that is \"Approve lands it, then removes its worktree and branch.\"\n3. keep: with no spare row, show nothing as Implement step 1 says, and move the HUMAN CHECK to a view that has a spare row; the observed case stays unmarked\nRecommend: 1 - it marks the case in Why without hiding any line the owner reads before approving\nDecision key: tui.pane-hidden-steps-row",
  "decision": "header: with no spare row, append `+N step lines hidden` (dim) to the `Run ...` header line; no card line is lost",
  "rationale": "Answered in ork on 2026-12-14: Where does the hidden-lines marker go when the card leaves no spare row, as in approval-card-unrendered at 80x24? (S1876)",
  "refs": [
    "S1876"
  ],
  "history": [
    {
      "date": "2026-12-14",
      "event": "ask"
    },
    {
      "date": "2026-12-14",
      "event": "decide"
    }
  ]
}
---
