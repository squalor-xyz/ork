---
{
  "id": 1367,
  "title": "Spec draft of S1355 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1355-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "via": "standing delegation, ork session 2026-12-20",
  "created": "2026-12-20",
  "decided_at": "2026-12-20",
  "context": "Question: Where does the outer-loop skill text live?\nOptions:\n1. Extend ork-tick: grow `ai_tick.md` and keep `ork ai tick` and the `ork-tick` skill. No new subcommand or install path.\n2. New skill: add `ork ai orchestrator` and an `ork-orchestrator` skill beside `ork` and `ork-tick`, with its own install paths and usage text.\nRecommend: 1 - the tick guide is already the orchestrator's skill, and a second file would split one procedure.\nDecision key: orchestrator.skill-location\n\nQuestion: Which rule does the PreToolUse hook enforce?\nOptions:\n1. Block blind confirm: deny `ork run P ID --yes` with no `--answer` while `--questions` exits 3 (open spec questions or findings).\n2. No new hook: SessionStart stays the only hook, and the rules stay in the skill text.\n3. Block push or landing races: deny `git push` while another orchestrator holds index.lock.\nRecommend: 1 - it is the exact failure from S1280, and it enforces the rule without needing daemon state.\nDecision key: orchestrator.pretool-rule",
  "decision": "1 extend ork-tick; 1 block blind confirm",
  "rationale": "Routine; delegate took the recommendation under Jon's standing rule.",
  "refs": [
    "S1355"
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
