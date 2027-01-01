---
{
  "id": 1605,
  "title": "Spec draft of S1877 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1877-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: Which ROOT paths may ork run in a slice Check row, outside the role sandbox?\nContext: A substituted ROOT path is outside the worktree, and today ork does not run such a row (except a go run over cited paths, adj 1309). adj 345 already lets a role's Bash call name the main checkout's .scratch/.\nOptions:\n1. Scratch only: ork runs rows whose outside paths are all under the main checkout's .scratch/, however written, including writes there.\n2. Renders only: ork runs only a -renders value under the main checkout's .scratch/; any other ROOT word stays orchestrator-run.\n3. Substitute only: no new access; a row with a ROOT path is recorded as not run, so nothing lands in the worktree and nothing renders.\nRecommend: 1 - it matches the adj 345 boundary and makes the reported line run as written.\nDecision key: checks.root-placeholder",
  "refs": [
    "S1877"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
