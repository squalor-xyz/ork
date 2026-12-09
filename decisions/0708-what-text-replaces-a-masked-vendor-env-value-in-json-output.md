---
{
  "id": 708,
  "title": "What text replaces a masked vendor_env value in --json output?",
  "status": "decided",
  "key": "registry.vendor-env-mask-text",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "adj 701 masks vendor_env values in projects list/set/show --json.",
  "options": [
    {
      "label": "stars",
      "summary": "print AGENTS.md CHANGELOG.md CLAUDE.md LICENSE NOTICE PROJECT.md README.md assets build-in-home-dir.sh build-only-in-home-dir.sh cmd decisions docs go.mod go.sum human-checks-todo.md internal landed-changed run-in-home-dir.sh spike testdata for every value, empty included"
    },
    {
      "label": "word",
      "summary": "print <masked> for every value"
    },
    {
      "label": "empty",
      "summary": "print an empty string"
    }
  ],
  "recommendation": {
    "label": "stars",
    "reasoning": "Recommended in the interactive question."
  },
  "decision": "stars",
  "rationale": "Owner chose '***' in an interactive question, relay session 8d711f67, 2026-11-29.",
  "refs": [
    "S192"
  ],
  "history": [
    {
      "date": "2026-11-29",
      "event": "ask"
    },
    {
      "date": "2026-11-29",
      "event": "decide"
    }
  ]
}
---
