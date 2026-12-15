---
{
  "id": 1150,
  "title": "Chain of a done parent: what does the plan say",
  "status": "decided",
  "key": "run.sliver-chain-done-parent",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-11",
  "decided_at": "2026-12-11",
  "context": "Question: Chain of a done parent: what does the plan say\nOptions:\n1. WARN: keep the standalone warning on the chain's first sliver (current behavior; the chain still runs in the parent's worktree)\n2. SILENT: a chain of a done parent runs in the parent's worktree with no standalone warning\n3. REFUSE: refuse `--slivers` on a done parent, as a sliver of a done parent is not run as a chain\nRecommend: 2 - the chain already runs in the parent's worktree, so the standalone warning is wrong for it; the S1792 rule covers single slivers only\nDecision key: run.sliver-chain-done-parent",
  "decision": "2",
  "rationale": "Answered in ork on 2026-12-12: Chain of a done parent: what does the plan say",
  "refs": [
    "S1792"
  ],
  "history": [
    {
      "date": "2026-12-11",
      "event": "ask"
    },
    {
      "date": "2026-12-11",
      "event": "decide"
    }
  ]
}
---
