---
{
  "id": 1359,
  "title": "Spec draft of S1332 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1332-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: Build the parity/scenarios check in ork, given that slicer-go adj 7 decided to delete parity/?\nOptions:\n1. Build gated: add the check, active only when the checkout has `parity/harness.go` (as drafted). It costs little and does nothing once `parity/` is gone.\n2. Close as moot: drop S1332 and its four duplicates once `parity/` is deleted from slicer-go. Nothing is added to ork.\n3. Make it generic: flag any Files path that is a directory (a trailing slash) where the slice's other text implies per-file items. This needs a new rule, and the slice does not specify one.\nRecommend: 2 - the layout this check protects is already decided for deletion, and an ork check tied to slicer-go's `parity/` adds project-specific code with no lasting use.\nDecision key: speccheck.parity-scenarios-files",
  "decision": "2 close as moot",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule: slicer-go adj 7 deletes parity/.",
  "refs": [
    "S1332"
  ],
  "history": [
    {
      "date": "2026-12-20",
      "event": "ask"
    },
    {
      "date": "2026-12-20",
      "event": "decide"
    }
  ]
}
---
