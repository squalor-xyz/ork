---
{
  "id": 1208,
  "title": "Spec draft of S1814 needs an owner answer",
  "status": "withdrawn",
  "key": "autopilot.s1814-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Claude",
  "created": "2026-12-15",
  "decided_at": "2026-12-16",
  "context": "Question: What should S1814 change in ork?\nOptions:\n1. Doc guidance: add a note to docs/guide.md that a project records a ready venv, or a blocked network-install check, as an `--env-line`. No code change.\n2. Close as handled: the existing `--env-line` already does this, so set the prism line by hand and make no ork change.\n3. New field: add a per-project field, for example a python interpreter path, that ork puts in the brief. This adds a data model and brief text.\nRecommend: 1 - the mechanism exists, the fact is project-specific, and only the guidance is missing.\nDecision key: briefs.project-tool-setup",
  "rationale": "Superseded: the draft's question was settled by adj 1215, cited in the slice's spec or decided under the draft's own key. Cleanup of an old autopilot draft ask, 2026-12-16.",
  "refs": [
    "S1814"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "withdraw"
    }
  ]
}
---
