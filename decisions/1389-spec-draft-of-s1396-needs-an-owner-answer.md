---
{
  "id": 1389,
  "title": "Spec draft of S1396 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1396-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-21",
  "created": "2026-12-21",
  "decided_at": "2026-12-21",
  "context": "Question: How does the check decide that a ported Python function has no Go counterpart?\nOptions:\n1. Called-name scan: read the cited Python function body and flag called helpers with no Go declaration of the same name (case and underscores ignored) anywhere in the checkout. The slice text must not already name them.\n2. Marker line: the spec writes a `Ports:` line naming each Python function and its Go target. The check flags a target that no Go file declares and no Files path would hold.\n3. Title-only: flag any `Port` of a Python function when Files lists no Go package outside `internal/cli`. This is cheaper but cannot tell whether a counterpart exists.\nRecommend: 1 - it matches S56's evidence (`heal_render` called, no Go heal function) and needs no new spec syntax.\nDecision key: speccheck.ported-call-counterpart",
  "decision": "1 called-name scan",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1396"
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
