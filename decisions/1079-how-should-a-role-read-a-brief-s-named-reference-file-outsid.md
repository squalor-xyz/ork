---
{
  "id": 1079,
  "title": "How should a role read a brief's named reference file outside the worktree",
  "status": "decided",
  "key": "roles.reference-copy-in",
  "asked_by": "Claude",
  "decided_by": "Jon",
  "recorded_by": "Claude",
  "via": "chat",
  "created": "2026-12-08",
  "decided_at": "2026-12-08",
  "context": "slicer-go S70 implementer refused a Read of slicer/tests/test_ids.py",
  "options": [
    {
      "label": "copy",
      "summary": "Copy the file into the role's temp dir"
    },
    {
      "label": "allow",
      "summary": "Allow reads of named paths outside the worktree"
    }
  ],
  "recommendation": {
    "label": "copy"
  },
  "decision": "copy",
  "rationale": "Jon, ork session 2026-12-08: 'yeah, copyin'",
  "refs": [
    "S1593"
  ],
  "history": [
    {
      "date": "2026-12-08",
      "event": "ask"
    },
    {
      "date": "2026-12-08",
      "event": "decide"
    }
  ]
}
---
