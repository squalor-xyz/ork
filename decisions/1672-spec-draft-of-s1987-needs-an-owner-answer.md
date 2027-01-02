---
{
  "id": 1672,
  "title": "Spec draft of S1987 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1987-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2027-01-02",
  "decided_at": "2027-01-02",
  "context": "Question: How should ork catch a changed string template that a project's docs still quote?\nRoutine: yes\nThe feedback names squalify's `DialectSelector.cs` and `docs/descriptor.md`, and ork serves many projects.\nOptions:\n1. Generic brief section: the reviewer and gate briefs list docs lines that still hold a phrase from a changed string, with no configuration.\n2. Configured pairs: each project declares source and doc pairs, and ork flags a changed source whose doc is untouched; more precise, but a new config interface that each project must maintain.\n3. Leave it to the project: retire this slice and let squalify guard the pair with its own test or guidance.\nRecommend: 1 - it covers every project with no setup, and it is advisory, so a false positive costs little.\nDecision key: review.docs-quoting-changed-strings",
  "decision": "review.docs-quoting-changed-strings: 1 - Generic brief section",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S1987 needs an owner answer",
  "refs": [
    "S1987"
  ],
  "history": [
    {
      "date": "2027-01-02",
      "event": "ask"
    },
    {
      "date": "2027-01-02",
      "event": "decide"
    }
  ]
}
---
