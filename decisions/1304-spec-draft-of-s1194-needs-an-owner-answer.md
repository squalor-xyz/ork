---
{
  "id": 1304,
  "title": "Spec draft of S1194 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1194-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "The spec check brief already carries the parsed `paths` of a stored Files section. S1189 edits the same Helpers block in `internal/engine/brief.go`, so options 2 and 3 should be built after it. With option 1, retire S1194 instead of running it. Options 2 to 4 need a new draft.\n\nQuestion: How should a spec checker confirm how a Files span parses?\nOptions:\n1. retire: change nothing and retire S1194; the checker reads `paths` in the Slice block\n2. name-paths: the spec draft and spec check briefs say that `paths` is slicer's parse of the stored Files section; no allowlist change\n3. api-helper: add a narrow `ork api` command that parses a proposed span; whether slicer offers a parser command for it is unchecked\n4. python-c: allow `python3 -I -c` for spec roles, which runs arbitrary code and reverses the no-interpreters note\nRecommend: 1 - stored spans are already parsed in the brief, and adj 1267 retired the similar Python slicer probe\nDecision key: launch.spec-check-paths-probe",
  "decision": "Option 1, retire: change nothing and retire S1194; the checker reads paths in the Slice block.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-17).",
  "refs": [
    "S1194"
  ],
  "history": [
    {
      "date": "2026-12-17",
      "event": "ask"
    },
    {
      "date": "2026-12-17",
      "event": "decide"
    }
  ]
}
---
