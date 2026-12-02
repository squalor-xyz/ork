---
{
  "id": 860,
  "title": "What does the lineup editor's run-only line say now that an unedited plan runs the matrix Gate chain (S829)?",
  "status": "decided",
  "key": "ui.lineup-gate-line",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "S829: internal/tui/lineup.go:297 and docs/dashboard.md:1979 say 'Run only; gate follows reviewer.', which is no longer true for an unedited plan after S810.",
  "options": [
    {
      "label": "reviewer-edit-sets-gate",
      "summary": "Run only; a reviewer edit also sets the gate."
    },
    {
      "label": "gate-from-matrix",
      "summary": "Run only; gate from the matrix unless the reviewer is edited."
    },
    {
      "label": "run-only",
      "summary": "Run only. (drop the gate clause)"
    }
  ],
  "recommendation": {
    "label": "reviewer-edit-sets-gate",
    "reasoning": "It is the text the UI pass proposed, it states the one case the owner controls from this editor (adj 810's rule at docs/design.md:3341-3345), and it is short enough for 80 columns."
  },
  "decision": "reviewer-edit-sets-gate",
  "rationale": "Standing delegation 2026-11-29 ('just go with your best suggestions'); routine call while speccing S829, 2026-12-02",
  "refs": [
    "S829"
  ],
  "history": [
    {
      "date": "2026-12-02",
      "event": "ask"
    },
    {
      "date": "2026-12-02",
      "event": "decide"
    }
  ]
}
---
