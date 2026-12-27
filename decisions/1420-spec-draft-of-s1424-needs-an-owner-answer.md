---
{
  "id": 1420,
  "title": "Spec draft of S1424 needs an owner answer",
  "status": "open",
  "key": "autopilot.s1424-draft",
  "asked_by": "ork autopilot",
  "created": "2026-12-27",
  "context": "Question: Which searched files should the wrapped-phrase warning read?\nThe title says \"prompt files\", which could mean ork's own prompt folder or any prose file a project keeps prompts in.\nOptions:\n1. markdown: every `.md` file the rg command names or walks, in any project\n2. ork-prompts: only files under `internal/roles/prompts`\n3. all-text: every file the rg command names or walks, skipping binary files\nRecommend: 1 - prompts are Markdown, it needs no path specific to ork, and wrapped prose in docs causes the same miscount.\nDecision key: checks.wrapped-count-files",
  "refs": [
    "S1424"
  ],
  "history": [
    {
      "date": "2026-12-27",
      "event": "ask"
    }
  ]
}
---
