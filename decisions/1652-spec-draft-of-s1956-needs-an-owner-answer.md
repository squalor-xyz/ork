---
{
  "id": 1652,
  "title": "Spec draft of S1956 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1956-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-01",
  "context": "Question: How should ork handle an Edit with an empty new_string that would join lines?\nRoutine: yes\nClaude Code's Edit tool is not ork's, so ork cannot keep the newline or change the tool's success message. The approval hook can act before the call runs.\nOptions:\n1. Deny with the fix: the hook denies only calls that would join lines or skip matches, and says how to do the change safely, as adj 999 does for the extra tab.\n2. Rewrite the call: the hook changes the tool input so that the newline stays; this is new hook output, and it cannot express every mixed case in one Edit.\n3. Prompt line only: tell claude roles about the behaviour in their prompt and block nothing.\nRecommend: 1 - it is exact, it follows the adj 999 precedent, and it does not silently change what the model asked for.\nDecision key: launch.edit-empty-replacement\n\nQuestion: Which roles get the empty-replacement denial?\nThe reported run does not say which vendor ran. Cloud write roles run a paths-only hook (adj 497), so covering them adds one more rule to it, as adj 1470 did for the unscoped Grep.\nOptions:\n1. All hooked: claude-local roles and cloud claude write roles.\n2. Local only: claude-local roles, leaving the cloud paths-only hook as it is.\nRecommend: 1 - the behaviour is in Claude Code's Edit tool, so cloud implementers are exposed to it too.\nDecision key: launch.edit-guard-scope",
  "refs": [
    "S1956"
  ],
  "history": [
    {
      "date": "2027-01-01",
      "event": "ask"
    }
  ]
}
---
