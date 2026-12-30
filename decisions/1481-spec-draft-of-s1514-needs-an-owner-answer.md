---
{
  "id": 1481,
  "title": "Spec draft of S1514 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1514-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "standing delegation, orchestrator session 2026-12-30",
  "created": "2026-12-30",
  "decided_at": "2026-12-30",
  "context": "Question: Where should ork flag a spec that builds on an unlanded slice?\nThe sections above cover only the detector. Option 1 adds `internal/engine/speccheck.go` and a test of the brief section. Options 2 and 3 also need the run start code and a test of the stop, which are not traced yet.\nOptions:\n1. Spec-check list: an advisory list in the spec-check brief, like the S1276 list; the role judges each line\n2. Start stop: starting the run stops with the lines until the other slice lands or the owner overrides\n3. Both: the advisory list in the spec check, and the stop at run start\nRecommend: 1 - it follows the other spec lints, and a name match can be wrong, so a role should judge it before anything blocks\nDecision key: spec.unlanded-ref-surface\n\nQuestion: Which other slices should ork search for the flag or symbol?\nThe detector takes the slices as input, so this sets only what gathers them. S1498's finished spec cites S1496 by id.\nOptions:\n1. Cited and dependencies: only slices the spec cites by id, plus its depends_on\n2. All open: every slice that is not done and has a spec\nRecommend: 1 - it covers the S1498 case with a few slicer reads and fewer false matches, but misses a slice the spec never names\nDecision key: spec.unlanded-ref-scope",
  "decision": "spec.unlanded-ref-surface: 1 - Spec-check list\nspec.unlanded-ref-scope: 1 - Cited and dependencies",
  "rationale": "Routine question; recommended options under Jon's standing delegation (session 2026-12-30).",
  "refs": [
    "S1514"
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
