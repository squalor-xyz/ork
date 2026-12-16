---
{
  "id": 1237,
  "title": "What does refile do when local-only commits change a slice or adj record that origin already has?",
  "status": "decided",
  "key": "filing.refile-local-edits",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: What does refile do when local-only commits change a slice or adj record that origin already has?\nThe repeat check on tool feedback adds a note to an existing slice (`internal/engine/toolfeedback.go`, `FileToolFeedback`), so a clashing filing can carry such notes. Resetting to origin would drop them unless refile handles them.\nOptions:\n1. carry-notes: replay notes added to existing slices onto origin's copy, and refuse on any other edit to an existing slice or record\n2. refuse-all: refuse on any edit to an existing slice or record, and name it\nRecommend: 1 - added notes can be replayed without overwriting anything, and refusing on them would block the tool-feedback clashes this slice is for.\nDecision key: filing.refile-local-edits",
  "decision": "carry-notes: replay notes added to existing slices onto origin's copy, and refuse on any other edit to an existing slice or record",
  "rationale": "Answered in ork on 2026-12-16: What does refile do when local-only commits change a slice or adj record that origin already has? (S1821)",
  "refs": [
    "S1821"
  ],
  "history": [
    {
      "date": "2026-12-15",
      "event": "ask"
    },
    {
      "date": "2026-12-15",
      "event": "decide"
    }
  ]
}
---
