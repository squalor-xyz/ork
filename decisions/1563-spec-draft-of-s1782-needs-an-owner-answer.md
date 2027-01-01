---
{
  "id": 1563,
  "title": "Spec draft of S1782 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1782-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: Which brief should name the CLI output strings that no test holds?\nRoutine: yes\nOptions:\n1. UI brief only: add the sentence to the flagged line of the CLI render fixtures section, where the report came from\n2. UI and gate briefs: also mark untested strings in the gate's \"CLI output no render shows\" section\n3. Gate brief only: mark them only at the gate, which already asks for a check through the tests\nRecommend: 1 - the evidence names the UI brief's section, and this is the smallest change\nDecision key: ui.cli-untested-output-brief\n\nQuestion: Where should ork search to decide that a test holds an output string?\nRoutine: yes\nOptions:\n1. CLI tests and testdata: string literals of `_test.go` files and the text of `testdata` files under `internal/cli`\n2. Whole repository: the same search over every package's tests and testdata\nRecommend: 1 - the flagged strings come from `internal/cli`, and a wider search would more often count an unrelated match as coverage\nDecision key: ui.cli-untested-output-scope",
  "decision": "ui.cli-untested-output-brief: 1 - UI brief only\nui.cli-untested-output-scope: 1 - CLI tests and testdata",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1782 needs an owner answer",
  "refs": [
    "S1782"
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
