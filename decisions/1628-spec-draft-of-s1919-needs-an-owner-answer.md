---
{
  "id": 1628,
  "title": "Spec draft of S1919 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1919-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: How should ork api cut down the repeated stale-build note?\nRoutine: yes\nThe title offers two ways. Once per temp directory needs a small marker file, written by an otherwise read-only command. Filtering by changed file writes nothing, but hides the warning on unchanged files, whose output can still come from old codemap code.\nOptions:\n1. once-per-temp-dir: print on the first call for each checkout and build in each TMPDIR (once per role round), recorded by a marker file there\n2. changed-file-only: print on every call whose result names a file that differs from the build commit, and on no other call\nRecommend: 1 - every role still gets the warning, and it also answers the same report in S1953\nDecision key: api.codemap-note-frequency",
  "decision": "api.codemap-note-frequency: 1 - once-per-temp-dir",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1919 needs an owner answer",
  "refs": [
    "S1919"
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
