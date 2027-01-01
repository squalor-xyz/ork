---
{
  "id": 1571,
  "title": "Spec draft of S1796 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1796-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-01",
  "decided_at": "2027-01-01",
  "context": "Question: Which briefs flag resume wording for a local implementer?\nRoutine: yes\nThe spec check already knows which items have a local planned implementer. The spec draft does not, so the daemon would have to plan the lineup for it too.\nOptions:\n1. spec-check-only: only the spec check brief lists the lines; engine change only.\n2. check-and-draft: the spec draft brief lists them too; this adds `internal/daemon/specdraft.go`, `internal/engine/specdraft.go` and their tests.\nRecommend: 1 - the spec check judges the finished text, including text a draft wrote, with no new daemon plumbing.\nDecision key: spec.resume-wording-surface",
  "decision": "spec.resume-wording-surface: 1 - spec-check-only",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1796 needs an owner answer",
  "refs": [
    "S1796"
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
