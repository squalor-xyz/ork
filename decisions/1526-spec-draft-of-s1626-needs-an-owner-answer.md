---
{
  "id": 1526,
  "title": "Spec draft of S1626 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1626-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-31",
  "context": "Much of the S73 report is already covered: cited paths can be read, searched and globbed (adj 1029, adj 1243). `git ls-files` there is still denied.\n\nQuestion: How should a role list files in a reference repository that its slice cites?\nOptions:\n1. Point to read tools: no new access; the brief and the denial reason say to use Read, Grep and Glob.\n2. Admit git ls-files: the hook also allows `git -C DIR ls-files` under a cited directory; this widens the hook and runs git against another repository's own config.\n3. Retire as covered: no code, since Glob already lists files in a cited path.\nRecommend: 1 - it removes the dead end without widening access, as adj 1358 did for denied Check lines.\nDecision key: roles.cited-git-read",
  "refs": [
    "S1626"
  ],
  "history": [
    {
      "date": "2026-12-31",
      "event": "ask"
    }
  ]
}
---
