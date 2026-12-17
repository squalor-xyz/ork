---
{
  "id": 1314,
  "title": "Do the project's ref_bundle copies count as named modules whose dependencies are listed?",
  "status": "decided",
  "key": "roles.port-dependency-bundle",
  "asked_by": "Jon Robbins",
  "decided_by": "Jon Robbins",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "Question: Do the project's ref_bundle copies count as named modules whose dependencies are listed?\nOptions:\n1. exclude-bundle: only the slice's cited files and hand-staged copies are searched; bundle copies still count as present.\n2. include-bundle: bundle copies are searched too; a widely imported one such as errors.py adds a long list to every run of the project, including slices that port nothing.\nRecommend: 1 - the bundle holds project-wide support files, not the module a slice ports.\nDecision key: roles.port-dependency-bundle",
  "decision": "exclude-bundle: only the slice's cited files and hand-staged copies are searched; bundle copies still count as present.",
  "rationale": "Answered in ork on 2026-12-17: Do the project's ref_bundle copies count as named modules whose dependencies are listed? (S1221)",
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
