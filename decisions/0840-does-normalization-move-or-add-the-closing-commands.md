---
{
  "id": 840,
  "title": "Does normalization move or add the closing commands?",
  "status": "decided",
  "key": "spec.draft-check-closers",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-01",
  "decided_at": "2026-12-01",
  "context": "S808 spec draft, 2026-12-01.",
  "options": [
    {
      "label": "reorder-only",
      "summary": "Reorder only: prose, then the commands in the drafter's order with duplicates dropped, then `[HUMAN` items; the draft prompt already tells the role to end with the project's closing commands"
    },
    {
      "label": "force-ork's-five",
      "summary": "Force ork's five: a constant list (`go test ./...`, `go vet ./...`, `gofmt -l .`, `slicer check`, `adj lint`) is moved to the end or added, as `.scratch/normcheck.py` does for four of them"
    },
    {
      "label": "read-them-from-the-project",
      "summary": "Read them from the project: a new registry field or a section of its AGENTS.md names the closing commands"
    }
  ],
  "recommendation": {
    "label": "reorder-only",
    "reasoning": "ork has no list of closing commands, and option 2 would force ork's five on other projects."
  },
  "decision": "reorder-only",
  "rationale": "Jon, session 8d711f67, 2026-12-01, chat reply 'Do reorder only' (closing commands: reorder only, add none); supersedes adj 835.",
  "supersedes": [
    835
  ],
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
      "note": "supersedes 835"
    }
  ]
}
---
