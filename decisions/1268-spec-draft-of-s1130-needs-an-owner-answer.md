---
{
  "id": 1268,
  "title": "Spec draft of S1130 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1130-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "S1697 asks for the same grant (`python3 -I TMPDIR/script.py` for reviewers), so the answer here covers it too. The pending S1123 and S1128 questions are related but separate: they are about running worktree code.\n\nQuestion: May a claude reviewer run its own Python script from its temp dir with python3 -I?\nOptions:\n1. allow: admit `python3 -I TMPDIR/*`, with reference and cited paths as arguments; the script is arbitrary code and is not confined to reads\n2. retire: change nothing and retire S1130 and S1697; reviewers keep using grep output and the slice's tests\nRecommend: 1 - a claude reviewer can already run its own code through `go test -overlay` or `python3 -m unittest discover -s TMPDIR`, so this adds little new power, though adj 985 declined `python3 -c` for the spec check\nDecision key: launch.reviewer-temp-python\n\nQuestion: Which roles get the temp-dir Python script grant?\nOptions:\n1. reviewer-gate: the claude and claude-local reviewer and gate, as for `python3 -m unittest` (adj 917)\n2. reviewer-only: only the claude and claude-local reviewer, as the slice title says\nRecommend: 1 - the gate judges the same evidence, and the unittest and check-ignore grants went to both\nDecision key: launch.reviewer-temp-python-roles",
  "decision": "launch.reviewer-temp-python = 1, allow: admit python3 -I TMPDIR/*, with reference and cited paths as arguments. launch.reviewer-temp-python-roles = 1, reviewer-gate: the claude and claude-local reviewer and gate. Covers S1130 and S1697.",
  "rationale": "Owner answer (Jon Robbins, ork session 2026-12-16, chat): \"Yes both\", to allowing Claude reviewer and gate roles the project scripts listed in settings (adj 1266) and Python scripts from their own temp folder (adj 1268).",
  "refs": [
    "S1130"
  ],
  "history": [
    {
      "date": "2026-12-16",
      "event": "ask"
    },
    {
      "date": "2026-12-16",
      "event": "decide"
    }
  ]
}
---
