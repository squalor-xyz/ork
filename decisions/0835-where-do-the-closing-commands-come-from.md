---
{
  "id": 835,
  "title": "Where do the closing commands come from?",
  "status": "superseded",
  "key": "draft.check-closing-commands",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "S808 spec draft, 2026-12-01.",
  "options": [
    {
      "label": "move-only",
      "summary": "Move only: the normalizer moves the closing commands the role already wrote to the end. It needs a recognized list, and adds none."
    },
    {
      "label": "registry-derived",
      "summary": "Registry-derived: the project's registered check command (`check_command`), then `slicer check`, then `adj lint` when the project has adj. Missing ones are added."
    },
    {
      "label": "new-registry-field",
      "summary": "New registry field: a new per-project list of closing commands, for example including `go vet ./...` and `gofmt -l .`, appended in order when missing."
    }
  ],
  "recommendation": {
    "label": "new-registry-field",
    "reasoning": "`normcheck.py` hardcodes go vet, gofmt, slicer check and adj lint, and the registry's one check command covers only `go test ./...`. A new field adds data model."
  },
  "decision": "new-registry-field",
  "rationale": "Jon, session 8d711f67, 2026-12-01, AskUserQuestion 'Take recommendations (Recommended)' for S808's design questions; chose the recommendation.",
  "superseded_by": 840,
  "refs": [
    "S808"
  ],
  "history": [
    {
      "date": "2026-12-01",
      "event": "ask"
    },
    {
      "date": "2026-12-01",
      "event": "decide"
    },
    {
      "date": "2026-12-01",
      "event": "supersede",
      "note": "by 840"
    }
  ]
}
---
