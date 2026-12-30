---
{
  "id": 1493,
  "title": "Spec draft of S2229 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2229-draft",
  "asked_by": "ork autopilot",
  "decided_by": "ork-autopilot",
  "created": "2026-12-30",
  "decided_at": "2026-12-30",
  "context": "Question: How does the matrix name the row for spec drafting and carving?\nRoutine: yes\nOptions:\n1. rule-only: a rule phrase `Spec draft row (rNN)`, covering drafts and carves, with no project setting or flag.\n2. rule-and-setting: the same phrase plus a `spec_draft_rows` project setting and a `--spec-draft-rows` flag, mirroring the spec check.\nRecommend: 1 - the slice asks only that the matrix can name the row, and a setting can be added later.\nDecision key: roles.spec-draft-row-name\n\nQuestion: What happens when the named spec draft row cannot run?\nRoutine: yes\nOptions:\n1. refuse: only the draft rows run; when none can, the draft or carve fails with a message naming them.\n2. fall-back: the spec check rows follow the draft rows in the chain.\nRecommend: 1 - a fall-back would draft and carve on the trial's cheaper check model without saying so.\nDecision key: roles.spec-draft-row-fallback\n\nQuestion: Do matrix copy and sync treat a spec draft row like a spec check row?\nRoutine: yes\nOptions:\n1. keep-own: each project keeps its own draft row and rule, and the source's are not copied to a project that has its own spec check rule.\n2. copy: the source's draft row and rule are copied to every target, like its other rows.\nRecommend: 1 - it matches how the spec check row is kept today; with option 1, another project gets a draft row only by adding the rule itself or on a first sync with no spec check rule.\nDecision key: matrix.copy-spec-draft-row",
  "decision": "roles.spec-draft-row-name: 1 - rule-only\nroles.spec-draft-row-fallback: 1 - refuse\nmatrix.copy-spec-draft-row: 1 - keep-own",
  "rationale": "Decided by ork under the owner's standing delegation (project setting auto_answer_routine): Spec draft of S2229 needs an owner answer",
  "refs": [
    "S2229"
  ],
  "history": [
    {
      "date": "2026-12-30",
      "event": "ask"
    },
    {
      "date": "2026-12-30",
      "event": "decide"
    }
  ]
}
---
