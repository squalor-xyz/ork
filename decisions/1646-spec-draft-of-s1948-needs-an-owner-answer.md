---
{
  "id": 1646,
  "title": "Spec draft of S1948 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1948-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: Which `ork projects set` flags should the new render fixture run?\nRoutine: yes\nThe slice says \"the new field flags\" and names no list. Its evidence names `--spec-ahead-buffer`, and many older flags are also missing from the `projects-set` fixture.\nOptions:\n1. All uncovered: every field flag whose result line `projects-set` does not print, in five calls\n2. Newest only: just `--spec-ahead-buffer` and `--local-trial`, in one call\nRecommend: 1 - it covers every missing line at once for little extra test code\nDecision key: test.projects-set-render-flags",
  "decision": "test.projects-set-render-flags: 1 - All uncovered",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1948 needs an owner answer",
  "refs": [
    "S1948"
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
