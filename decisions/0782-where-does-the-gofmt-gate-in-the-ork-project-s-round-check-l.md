---
{
  "id": 782,
  "title": "Where does the gofmt gate in the ork project's round check live?",
  "status": "decided",
  "key": "project.check-command-gofmt",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S759/S762: formatting failures surface only at review.",
  "options": [
    {
      "label": "config-only",
      "summary": "set check_command to go vet ./... && go test ./... && test -z \".scratch/s274-ui/copy/internal/tui/zz_uipass_test.go\n.worktrees/S726/internal/slicercli/feedback_test.go\"; no code change"
    },
    {
      "label": "ork-runs-gofmt",
      "summary": "the go preset adds a gofmt step in the engine"
    },
    {
      "label": "script",
      "summary": "a checked-in scripts/check.sh"
    }
  ],
  "recommendation": {
    "label": "config-only",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "config-only",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S759"
  ],
  "history": [
    {
      "date": "2026-11-30",
      "event": "ask"
    },
    {
      "date": "2026-11-30",
      "event": "decide"
    }
  ]
}
---
