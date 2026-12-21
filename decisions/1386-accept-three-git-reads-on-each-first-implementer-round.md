---
{
  "id": 1386,
  "title": "Accept three git reads on each first implementer round?",
  "status": "decided",
  "key": "round.first-round-git-reads",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-21",
  "decided_at": "2026-12-21",
  "context": "Context: the Existing commits check adds three git reads to each first implementer round: `symbolic-ref` on the main checkout, `merge-base` and `diff` in the worktree. Two existing tests pin the per-round git read counts, and they fail now. The slice's spec was drafted ahead by ork (S863) and has not been reviewed by the owner.\n\nQuestion: Accept three git reads on each first implementer round?\nOptions:\n1. [change] Accept: keep the check and update the two budget tests to count the first round's reads.\n2. [change] Reuse the round's branch read: take the committed paths from the existing branch read, minus the paths git status lists, so no new git read is made; a file both committed and modified would be missed.\n3. [keep] Drop: drop the Existing commits check from S1386 and close the slice without it.\nRecommend: 1 - three local git reads per first round are cheap, the check covers the S983 mismatch, and the two tests only pin counts.\nDecision key: round.first-round-git-reads",
  "decision": "1 accept: keep the check and update the two budget tests to count the first round's reads.",
  "rationale": "Answered in ork on 2026-12-21: Accept three git reads on each first implementer round?",
  "refs": [
    "S1386"
  ],
  "history": [
    {
      "date": "2026-12-21",
      "event": "ask"
    },
    {
      "date": "2026-12-21",
      "event": "decide"
    }
  ]
}
---
