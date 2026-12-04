---
{
  "id": 931,
  "title": "Which file holds the TUI docs, and which the web dashboard docs?",
  "status": "decided",
  "key": "terms.tui-doc-file",
  "tags": [
    "docs"
  ],
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-04",
  "decided_at": "2026-12-04",
  "context": "adj 928 reserves dashboard for the web outputs. docs/dashboard.md (2905 lines) is the TUI's screens. It is cited by AGENTS.md:22 and :134, matrix rule u10 (slicer relay-roles show), internal/engine/states.go sliceTouchesUI (an exact match on docs/dashboard.md), README.md, PROJECT.md, docs/guide.md, docs/design.md, docs/how-it-works.md, docs/state.md, docs/slivering.md, docs/boundaries.md, four Go comments and two engine test reports, plus hundreds of done slice texts.",
  "options": [
    {
      "label": "rename",
      "summary": "git mv docs/dashboard.md docs/tui.md; update every live citation (docs, code, tests, AGENTS.md, rule u10); sliceTouchesUI matches docs/tui.md and docs/dashboard.md; done slice texts and adj records stay as history; a new docs/dashboard.md then holds the web outputs",
      "tradeoffs": "Names match the terms; one large mechanical slice; old slice text points at a file that changed meaning"
    },
    {
      "label": "keep-name",
      "summary": "keep docs/dashboard.md as the TUI doc and retitle its heading to TUI; the web outputs go in docs/web-dashboard.md",
      "tradeoffs": "No citation churn; the file name contradicts adj 928"
    }
  ],
  "recommendation": {
    "label": "rename",
    "reasoning": "adj 928 reserves the word; a file named dashboard.md about the TUI would keep the old meaning alive. Old slice texts are history and are not edited."
  },
  "decision": "rename",
  "rationale": "Jon, session 1783f04d, 2026-12-04, interactive question prompt: picked 'Rename to docs/tui.md (Recommended)'.",
  "refs": [
    "928"
  ],
  "history": [
    {
      "date": "2026-12-04",
      "event": "ask"
    },
    {
      "date": "2026-12-04",
      "event": "decide"
    }
  ]
}
---
