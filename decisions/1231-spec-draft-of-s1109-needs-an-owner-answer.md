---
{
  "id": 1231,
  "title": "Spec draft of S1109 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s1109-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "The sections above cover only the prompt fix, which both main options need: Codex and Grok spec roles get no write grant either way. They are complete for option 1. Option 2 needs more files and tests, so redraft if you pick it.\n\nQuestion: Should spec check, spec draft and carve get a temp-dir write grant, or just stop being told they can write?\nOptions:\n1. stop-saying: change only the three prompts; no permission change, and these roles still cannot write any file\n2. grant-claude: also give the three roles the Edit and Write grant on claude and claude-local (runner.go, brief.go, TMPDir in speccheck.go, specdraft.go and carve.go, and their tests); Codex and Grok still cannot write\nRecommend: 1 - adj 895 did not choose to extend the grant to the spec roles, and they run no tests that would need scratch files\nDecision key: roles.spec-temp-write",
  "decision": "roles.spec-temp-write: no grant; remove the scratch-file claim from the three prompts (adj 1239).",
  "rationale": "Jon answered in an interactive question in the wave session, 2026-12-15. He chose 'No grant', confirming adj 1239.",
  "refs": [
    "S1109"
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
