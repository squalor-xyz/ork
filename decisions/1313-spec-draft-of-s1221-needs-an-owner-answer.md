---
{
  "id": 1313,
  "title": "Spec draft of S1221 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1221-draft-2",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "This one point is still open. It decides only whether `ref_bundle` copies are searched for dependencies.\n\nQuestion: Do the project's ref_bundle copies count as named modules whose dependencies are listed?\nOptions:\n1. exclude-bundle: only the slice's cited files and hand-staged copies are searched; bundle copies still count as present.\n2. include-bundle: bundle copies are searched too; a widely imported one such as errors.py adds a long list to every run of the project, including slices that port nothing.\nRecommend: 1 - the bundle holds project-wide support files, not the module a slice ports.\nDecision key: roles.port-dependency-bundle",
  "decision": "Duplicate of adj 1314, decided as exclude-bundle: only the slice's cited files and hand-staged copies are searched; bundle copies still count as present.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-17).",
  "refs": [
    "S1221"
  ],
  "history": [
    {
      "date": "2026-12-17",
      "event": "ask"
    },
    {
      "date": "2026-12-17",
      "event": "decide"
    }
  ]
}
---
