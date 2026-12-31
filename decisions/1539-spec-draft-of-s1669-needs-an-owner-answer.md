---
{
  "id": 1539,
  "title": "Spec draft of S1669 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1669-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: How far should ork look for a test that reads the reverted file from disk?\nRoutine: yes\nThe slicer-go test behind this slice was not read, so which gap it hit is unknown. Option 1 can wrongly mark a test that reads another path through a variable while also naming the file in a literal. The result is a missing passes-in-full note.\nOptions:\n1. Helpers and unchanged files: follow same-directory test helpers and variables, and also name reading tests in unchanged test files\n2. Helpers only: follow helpers and variables, but only in the test files the slice changed\n3. Text only: keep the detection and only widen the intro sentence to cover os.ReadFile\nRecommend: 1 - it covers the most likely causes of the reported miss, and a false mark only withholds a claim\nDecision key: baseoverlay.disk-read-scope",
  "decision": "baseoverlay.disk-read-scope: 1 - Helpers and unchanged files",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1669 needs an owner answer",
  "refs": [
    "S1669"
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
