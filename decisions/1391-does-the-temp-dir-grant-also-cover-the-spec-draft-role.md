---
{
  "id": 1391,
  "title": "Does the temp-dir grant also cover the spec-draft role?",
  "status": "decided",
  "key": "launch.spec-check-temp-write",
  "decided_by": "Jon",
  "via": "AskUserQuestion, 2026-12-21 session (adj 1390)",
  "created": "2026-12-21",
  "decided_at": "2026-12-21",
  "context": "Raised by ork spec draft S1397 on 2026-12-21.",
  "options": [
    {
      "label": "check-only",
      "summary": "RoleSpecCheck only"
    },
    {
      "label": "check-and-draft",
      "summary": "RoleSpecCheck and RoleSpecDraft get the temp-dir write and the python3 -I TMPDIR/SCRIPT.py form"
    }
  ],
  "recommendation": {
    "label": "check-only"
  },
  "decision": "check-and-draft",
  "rationale": "Jon was asked about the spec-check and spec-draft roles and chose 'Temp-dir script' over the separate 'Spec check only' option, so the grant covers both roles.",
  "refs": [
    "S1397"
  ],
  "history": [
    {
      "date": "2026-12-21",
      "event": "ask"
    },
    {
      "date": "2026-12-21",
      "event": "decide"
    }
  ]
}
---
