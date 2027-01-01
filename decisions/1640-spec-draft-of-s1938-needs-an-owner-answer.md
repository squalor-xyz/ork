---
{
  "id": 1640,
  "title": "Spec draft of S1938 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1938-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: S1886 already removed the fixture lists this report would guard. What should happen to S1938?\nRoutine: yes\nA related gap is still live. `internal/engine/clifixtures_test.go` pins the exact fixtures of several source files, including `api.go`, `stats.go` and `dashboard.go`. S1859 had to edit that file too, and its Files did not list it. Options 2 and 3 address that gap instead, and either one needs a new spec draft.\nOptions:\n1. Retire: close S1938 as fixed by S1886 and change nothing.\n2. Retarget the report: have the spec check flag a new fixture when Files lacks `internal/engine/clifixtures_test.go` and the fixture prints a source file whose list is pinned there.\n3. Remove the pins: change those tests so a new fixture needs no edit to them, as S1886 did for the brief tests.\nRecommend: 1 - the file the slice names no longer needs an edit, so the report as titled would only give false findings.",
  "decision": "#1: 1 - Retire",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1938 needs an owner answer",
  "refs": [
    "S1938"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    },
    {
      "date": "2027-01-01",
      "event": "decide"
    }
  ]
}
---
