---
{
  "id": 1293,
  "title": "Spec draft of S1176 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1176-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-17",
  "decided_at": "2026-12-17",
  "context": "The command `git archive -h` was denied: \"Permission for this tool use was denied. It requires approval, and this session has no approval surface — nobody can answer a permission prompt here — so it was denied automatically.\" It was not run again. The git flag behaviour named below and in Implement step 2 is therefore from general knowledge and is not checked here.\n\nThe entry ends in `*`, so it also admits a second `-o` or `--output` (writing outside the temp dir), `--remote` with `--exec` (running a program) and `--add-file`. The reviewer can already run arbitrary Python (adj 1268), so a new entry adds convenience more than capability. The sections above hold only the common pinned entry. Option 1 also needs cloud deny rules in `internal/agent/claude/args.go`, a matching refusal in `internal/agent/claude/pretool.go` and tests for both. Option 3 drops the slice, as S1161 was retired (adj 1284).\n\nQuestion: How should the reviewer's git archive grant be bounded?\nOptions:\n1. pinned-and-denied: add the pinned entry and refuse a second output flag, --remote, --exec, --add-file and .. on cloud and local\n2. pinned-only: add the pinned entry and record the remaining flags as accepted risk, as for the cp grant (adj 726)\n3. retire: add no entry, since the reviewer's own Python script can already run git archive\nRecommend: 1 - it keeps the new entry to what the title asks for, writing into the temp dir\nDecision key: launch.reviewer-temp-archive\n\nThe title and the evidence name only the reviewer. The temp-dir Python grant went to the reviewer and gate, and the temp copy grant also went to the architect. The sections above cover the reviewer. A wider choice changes the condition in `internal/daemon/runner.go`, the brief condition and their tests.\n\nQuestion: Which roles get the git archive grant?\nOptions:\n1. reviewer: the claude and claude-local reviewer only\n2. reviewer-gate: the reviewer and the gate\n3. reviewer-gate-architect: the three roles that have the temp copy grant\nRecommend: 2 - the gate repeats the reviewer's end-to-end checks and already shares its Python grant\nDecision key: launch.reviewer-temp-archive-roles",
  "decision": "Retire S1176: add no git archive grant; the reviewer's own Python script can already run it.",
  "rationale": "Jon chose this option in the orchestrator session on 2026-12-17 (interactive question).",
  "refs": [
    "S1176"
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
