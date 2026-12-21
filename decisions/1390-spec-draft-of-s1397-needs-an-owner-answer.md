---
{
  "id": 1390,
  "title": "Spec draft of S1397 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1397-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "AskUserQuestion, 2026-12-21 session",
  "created": "2026-12-21",
  "decided_at": "2026-12-21",
  "context": "Question: How may a spec-check role run a Python probe?\nOptions:\n1. Inline -c, pinned: admit `python3 -I -c CODE` for the spec check and spec draft, with the hook denying any code that names a path outside the temp dir. This is the form the S64 spec check tried. The code is arbitrary and cannot be confined to reads, so it has a residual write risk (cf. adj 1268).\n2. Temp-dir script: let the spec-check roles write files under their temp dir, as a reviewer does, and admit the existing `python3 -I TMPDIR/SCRIPT.py` form. Writes stay in the temp dir, but spec roles gain a write tool.\n3. Spec check only: either form above, for the spec check role only and not the spec draft.\nRecommend: 2 - it reuses the form adj 1268 already decided and keeps `python3 -c` classed as a write.\nDecision key: launch.spec-check-python-probe",
  "decision": "2 temp-dir script: spec-check roles may write files under their temp dir, as a reviewer does, and run the existing python3 -I TMPDIR/SCRIPT.py form (adj 1268); python3 -c stays classed as a write.",
  "rationale": "Jon chose 'Temp-dir script (Recommended)'.",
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
