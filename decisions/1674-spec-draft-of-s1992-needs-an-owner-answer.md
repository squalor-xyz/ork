---
{
  "id": 1674,
  "title": "Spec draft of S1992 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1992-draft",
  "asked_by": "ork autopilot",
  "created": "2027-01-02",
  "context": "S2113, S2118 and S2132 report the same denial. The answer here applies to them too.\n\nQuestion: Should ork admit a project script by its absolute worktree path, or only tell the role to use the relative form?\nOptions:\n1. brief-only: the implementer's and part's brief says to run the script by its relative path; no allowlist changes.\n2. allow-absolute: ork also adds the worktree-pinned absolute form of each relative script entry at launch, which widens the implementer allowlist.\n3. docs-only: `docs/design.md` says only the relative form is allowed; the briefs and allowlist stay as they are.\nRecommend: 1 - it tells the role before it hits the denial and widens no permission.\nDecision key: launch.script-path-form",
  "refs": [
    "S1992"
  ],
  "history": [
    {
      "date": "2027-01-02",
      "event": "ask"
    }
  ]
}
---
