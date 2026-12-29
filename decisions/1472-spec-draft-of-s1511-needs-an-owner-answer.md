---
{
  "id": 1472,
  "title": "Spec draft of S1511 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1511-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-29",
  "context": "Question: How is the one edit given to ork mutate?\nOptions:\n1. line-range: `ork mutate PATH:N-M [--new TEXT] -run NAME PKG` deletes those lines, or replaces them with TEXT.\n2. old-new: `ork mutate PATH --old TEXT --new TEXT -run NAME PKG`, where TEXT must occur exactly once and an empty new text deletes.\n3. edit-files: `ork mutate PATH --old-file F --new-file G -run NAME PKG`, with the two texts written to the role's temp directory first.\nRecommend: 1 - a deletion needs no quoted code, cannot match twice, and uses the same anchor as the report line.\nDecision key: roles.mutate-edit-form\n\nQuestion: Which implementer allowlist gets Bash(ork mutate *)?\nOptions:\n1. go-preset: the go preset and built-in default, so implementers and parts of Go projects get it; saved lists stay as they are.\n2. opt-in: no preset changes; a project adds it with `ork projects set --allow`.\nRecommend: 1 - these roles can already edit files and run go test, and the command runs Go tests only.\nDecision key: launch.mutate-allowlist",
  "refs": [
    "S1511"
  ],
  "history": [
    {
      "date": "2026-12-29",
      "event": "ask"
    }
  ]
}
---
