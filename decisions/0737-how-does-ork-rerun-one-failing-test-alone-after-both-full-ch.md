---
{
  "id": 737,
  "title": "How does ork rerun one failing test alone after both full check runs are red?",
  "status": "decided",
  "key": "checks.rerun-failing-test-alone",
  "asked_by": "Jon",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-11-29",
  "decided_at": "2026-11-29",
  "context": "S701: rerun a failing test alone before spending a round.",
  "options": [
    {
      "label": "go-aware",
      "summary": "for a plain go test command, build go test <same flags> -count=1 -run '^(A|B)$' PKG from the output; other commands as today"
    },
    {
      "label": "setting",
      "summary": "a rerun command template setting"
    },
    {
      "label": "third-run",
      "summary": "a third whole-command run"
    },
    {
      "label": "name-only",
      "summary": "name the test only"
    }
  ],
  "recommendation": {
    "label": "go-aware",
    "reasoning": "Recommended by the spec draft."
  },
  "decision": "go-aware",
  "rationale": "Taken under Jon's standing delegation of 2026-11-29 (session 8d711f67): \"just go with your best suggestions ... Don't prompt me except for anything major\"; chose the recommendation.",
  "refs": [
    "S701"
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
