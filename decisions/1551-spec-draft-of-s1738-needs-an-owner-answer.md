---
{
  "id": 1551,
  "title": "Spec draft of S1738 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1738-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-31",
  "decided_at": "2026-12-31",
  "context": "Question: Which \"new field\" should ork warn about when no CLI render fixture uses it?\nRoutine: yes\nThe draft reads \"used by a fixture\" as: `internal/cli/render_test.go` names the field or its JSON name. Other CLI test files are not searched, because an assertion test that sets the field would hide the warning. The cost is a false warning when a fixture gets the field from a helper in another file, such as `pausedShow` in `show_test.go`.\nOptions:\n1. Diff-declared fields: only json-tagged struct fields this diff adds and a changed CLI file reads.\n2. Any field read: every exported field an added CLI line reads, including older ones, with more false warnings from names that are not fields.\n3. Shorter strings: no field check; lower the 8-byte minimum of the string warnings, which flags many common words.\nRecommend: 1 - it matches the title and the S1731 case with little noise, though it misses a field that an earlier slice added.\nDecision key: ui.cli-fixture-new-field\n\nQuestion: Where should the unused-field warning appear?\nRoutine: yes\nOptions:\n1. UI brief only: add it to the CLI render fixtures section the UI pass already reads.\n2. UI brief and gate: also show it in the gate brief and on the approval card, which needs a new run record field and card text.\nRecommend: 1 - the UI pass is the role that reported the gap and can act on it, and the change stays small.\nDecision key: ui.cli-fixture-field-warning",
  "decision": "ui.cli-fixture-new-field: 1 - Diff-declared fields\nui.cli-fixture-field-warning: 1 - UI brief only",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1738 needs an owner answer",
  "refs": [
    "S1738"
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
