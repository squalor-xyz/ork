---
{
  "id": 1468,
  "title": "Spec draft of S1490 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1490-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "via": "interactive question, ork orchestrator session 2026-12-30",
  "created": "2026-12-29",
  "decided_at": "2026-12-30",
  "context": "This widens what a role may run, and the title does not say how ork knows that a slice adds a dependency. `adj check launch.implementer-go-mod` returned not found. The draft leaves that condition open. Option 2 would also change the tests and steps that use the condition, and option 3 would make the slice unnecessary.\n\nQuestion: Which slices let the implementer run go mod download and go mod tidy?\nOptions:\n1. files-go-mod: only a slice whose Files section lists a go.mod path; ork adds the four exact entries at launch for the implementer and parts\n2. go-preset-always: every go preset implementer and part gets the four exact entries, with no per-slice condition\n3. retry-only: no allowlist change; the owner grants the commands for one run with ork retry --allow\nRecommend: 1 - it matches \"for slices that add dependencies\", is decided by code from the spec, and widens nothing for other slices\nDecision key: launch.implementer-go-mod",
  "decision": "files-go-mod: only a slice whose Files section lists a go.mod path; ork adds the four exact entries at launch for the implementer and parts",
  "rationale": "Jon, 2026-12-30, in an interactive question: 'Slices listing go.mod (Recommended)'.",
  "refs": [
    "S1490"
  ],
  "history": [
    {
      "date": "2026-12-29",
      "event": "ask"
    },
    {
      "date": "2026-12-30",
      "event": "decide"
    }
  ]
}
---
