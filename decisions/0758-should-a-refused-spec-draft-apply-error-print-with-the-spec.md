---
{
  "id": 758,
  "title": "Should a refused spec.draft-apply error print with the `spec draft failed: ` prefix under --apply?",
  "status": "decided",
  "key": "cli.spec-draft-apply-refusal-text",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "Question: Should a refused spec.draft-apply error print with the `spec draft failed: ` prefix under --apply?\nOptions:\n1. Keep the shared behaviour: refusals print bare (as every other command does); fix the spec's test wording.\n2. Special-case --apply: always print the prefix, even for refused errors (inconsistent with the interactive path).\nRecommend: 1 - it matches prompt.go and the interactive spec draft path; the spec's own step 5 (callWith) implies it.\nDecision key: cli.spec-draft-apply-refusal-text",
  "decision": "1",
  "rationale": "Answered in ork on 2026-11-30: Should a refused spec.draft-apply error print with the `spec draft failed: ` prefix under --apply?",
  "refs": [
    "S729"
  ],
  "history": [
    {
      "date": "2026-11-30",
      "event": "ask"
    },
    {
      "date": "2026-11-30",
      "event": "decide"
    }
  ]
}
---
