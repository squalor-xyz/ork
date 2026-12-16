---
{
  "id": 1218,
  "title": "Spec draft of S1819 needs an owner answer",
  "status": "withdrawn",
  "key": "autopilot.s1819-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Claude",
  "created": "2026-12-15",
  "decided_at": "2026-12-16",
  "context": "Context: S1864 is still open and covers much the same ground (\"build revert overlays for C# test and product files, or say plainly that none apply\"). adj 1154 records it as a duplicate of this slice. This draft builds no C# overlays.\n\nQuestion: What should the Base overlays section hold for a change in a worktree with no go.mod?\nOptions:\n1. Adapt: keep the section and its git show lines, and end it by saying that no revert overlay applies to this change.\n2. Leave out: give no Base overlays section for such a change, so the roles work out the git show commands themselves.\nRecommend: 1 - the ready base-version commands still help a read-only role, and one plain sentence stops it looking for a revert check.\nDecision key: brief.non-go-overlays",
  "rationale": "Superseded: the draft's question was settled by adj 1223, cited in the slice's spec or decided under the draft's own key. Cleanup of an old autopilot draft ask, 2026-12-16.",
  "refs": [
    "S1819"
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
