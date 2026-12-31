---
{
  "id": 1513,
  "title": "Spec draft of S1556 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1556-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: S1556 is already fixed by S1512. Close it without a run?\nRoutine: yes\nOptions:\n1. Close as duplicate: retire S1556 as already fixed by S1512, with no code change.\n2. Keep for another case: keep S1556 open and name a Files line that ork still reads wrongly.\nRecommend: 1 - the S1504 line shape is already covered by a passing test row from S1512.\n\nNotes on this round:\n- I ran the five focused tests and they passed. I did not run `go test ./...`, `go vet ./...`, `gofmt -l .`, `slicer check` or `adj lint`.\n- I changed nothing in the tree. `git status` shows the same four entries as at the start.",
  "decision": "#1: 1 - Close as duplicate",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1556 needs an owner answer",
  "refs": [
    "S1556"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    },
    {
      "date": "2026-12-31",
      "event": "decide"
    }
  ]
}
---
