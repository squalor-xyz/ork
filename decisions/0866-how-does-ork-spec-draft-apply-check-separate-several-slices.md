---
{
  "id": 866,
  "title": "How does ork spec draft --apply --check separate several slices' output?",
  "status": "decided",
  "key": "cli.spec-draft-check-blocks",
  "asked_by": "claude",
  "decided_by": "Jon",
  "recorded_by": "claude",
  "created": "2026-12-02",
  "decided_at": "2026-12-02",
  "context": "S847: with several ids each block runs into the next Spec draft of ID: header (internal/cli/specdraft.go:240-246).",
  "options": [
    {
      "label": "blank-and-indent",
      "summary": "A blank line between each id's block, and the QUESTION text indented two spaces under ID QUESTION:, as --apply indents Owner needed"
    },
    {
      "label": "headers-only",
      "summary": "Keep the text and add a == ID == header per slice"
    }
  ],
  "recommendation": {
    "label": "blank-and-indent",
    "reasoning": "The UI pass on S808 proposed it; it matches the Owner needed indentation in applyDraft."
  },
  "decision": "blank-and-indent",
  "rationale": "Standing delegation 2026-11-29 (\"just go with your best suggestions\"); routine call while speccing S847, 2026-12-02",
  "refs": [
    "S847"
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
