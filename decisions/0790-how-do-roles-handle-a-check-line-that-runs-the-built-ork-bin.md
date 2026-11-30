---
{
  "id": 790,
  "title": "How do roles handle a Check line that runs the built ork binary?",
  "status": "decided",
  "key": "launch.check-line-go-run",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-30",
  "decided_at": "2026-11-30",
  "context": "S754: Check lines like go -C DIR run ./cmd/ork ai feedback are denied for roles.",
  "options": [
    {
      "label": "brief-marks",
      "summary": "the brief tells roles not to run Check lines only ork runs; no allowlist change"
    },
    {
      "label": "narrow-allow",
      "summary": "allow go -C WORKTREE run ./cmd/ork ai feedback* for implementer and read-only roles"
    },
    {
      "label": "implementer-allow",
      "summary": "allow go -C WORKTREE run ./cmd/ork for the implementer only"
    }
  ],
  "recommendation": {
    "label": "brief-marks",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "brief-marks",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S754"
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
