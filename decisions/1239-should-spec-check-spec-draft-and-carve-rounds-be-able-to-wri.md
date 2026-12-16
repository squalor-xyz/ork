---
{
  "id": 1239,
  "title": "Should spec check, spec draft and carve rounds be able to write their temp directory?",
  "status": "decided",
  "key": "roles.spec-temp-write",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-15",
  "decided_at": "2026-12-15",
  "context": "Question: Should spec check, spec draft and carve rounds be able to write their temp directory?\nOptions:\n1. Grant: claude and claude-local spec rounds get the Edit and Write grant on their own temp directory, as reviewer, architect and gate do; prompts unchanged.\n2. Grant and reword: the same grant, and the three prompts also stop telling Codex and Grok rounds, which get no grant, that they may write scratch files.\n3. No grant: remove the scratch-file claim from the three prompts for every vendor.\nRecommend: 1 - it fixes the reported denial and follows what reviewer, architect and gate already do, though Codex and Grok prompts keep the same overstatement.\nDecision key: roles.spec-temp-write",
  "decision": "No grant: remove the scratch-file claim from the three prompts for every vendor.",
  "rationale": "Answered in ork on 2026-12-16: Should spec check, spec draft and carve rounds be able to write their temp directory? (S1109)",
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
