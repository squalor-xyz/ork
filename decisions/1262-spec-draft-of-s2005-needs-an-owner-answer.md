---
{
  "id": 1262,
  "title": "Spec draft of S2005 needs an owner answer",
  "status": "decided",
  "key": "autopilot.s2005-draft",
  "asked_by": "ork autopilot",
  "decided_by": "Jon Robbins",
  "recorded_by": "Claude",
  "created": "2026-12-16",
  "decided_at": "2026-12-16",
  "context": "S1875 and S1960 (both v1.6) report the same trailing-space loss. S1960 already carries a note calling it a possible duplicate of S1875. Whatever you pick here probably settles those two as well.\n\nThe sections above hold the prompt text, which options 1 and 2 share. Option 2 would also need `internal/agent/claude/pretool.go`, its test and more doc text. It only works if the hook sees `new_string` before the vendor CLI strips it, which this draft did not verify.\n\nQuestion: How should ork handle the edit tool dropping trailing spaces?\nOptions:\n1. Prompt warning: tell the implementer, part and claude-local prompts how to keep the space, with no code change\n2. Warning plus hook deny: also have the approval hook deny an Edit whose new_string has a line ending in a space or tab, after a probe shows the hook sees it\n3. Drop: close S2005 as vendor behavior that ork does not handle\nRecommend: 1 - it is small and covers cloud and claude-local Claude roles without depending on unverified vendor behavior\nDecision key: roles.edit-trailing-space",
  "decision": "Option 1, prompt warning: tell the implementer, part and claude-local prompts how to keep a trailing space, with no code change.",
  "rationale": "Recommended option, taken under Jon's 2026-11-29 delegation of routine questions (session 2026-12-16): small, and it does not depend on unverified vendor behavior.",
  "refs": [
    "S2005"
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
