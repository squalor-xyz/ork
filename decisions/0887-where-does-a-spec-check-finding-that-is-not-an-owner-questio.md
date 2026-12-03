---
{
  "id": 887,
  "title": "Where does a spec-check finding that is not an owner question go?",
  "status": "decided",
  "key": "roles.spec-check-findings",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "Four brief texts ask the spec check to report a non-question finding (internal/roles/prompts/spec-check.md:40 from S881 and :76-77; internal/engine/abspathcmds.go:65 from S889; internal/engine/anchorquotes.go:79 from S867), but ParseSpecCheck (internal/engine/speccheck.go:827-841) accepts only Ready or a Question: block, so such a report is a shape error. S893 is specced on option notice and held until this is decided.",
  "options": [
    {
      "label": "notice",
      "summary": "Under a Ready slice, Finding: lines; the slice stays ready and each finding is shown as a notice in the spec-check result. Size M, no new UI element."
    },
    {
      "label": "brief",
      "summary": "As notice, and ork also carries the findings into every role brief of the item's run as a Spec check findings section. Size M/L."
    },
    {
      "label": "question",
      "summary": "No format change; the prompt turns each finding into a fix / as-written question, which holds the slice until the owner answers. Size S."
    }
  ],
  "recommendation": {
    "label": "notice",
    "reasoning": "Smallest change that keeps the slice ready and puts the finding where the owner already reads spec-check output; the fix lands in the spec, not a side channel."
  },
  "decision": "notice",
  "rationale": "Jon in the wave session 2026-12-02, on the dashboard's Needs you list: 'Answer all those questions for me'; the recommended option is taken.",
  "refs": [
    "S893"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    }
  ]
}
---
