---
{
  "id": 1023,
  "title": "How should ork api output name a file read from the run refs dir?",
  "status": "decided",
  "key": "roles.api-refs-paths",
  "asked_by": "Jon",
  "decided_by": "Jon",
  "created": "2026-12-06",
  "decided_at": "2026-12-06",
  "context": "ork api outline, sym and refs on a refs-dir file print paths relative to the refs dir. The spec marks this *proposed* (`internal/codemap/codemap.go:1010`, `locate` returns `rel` against the root, which is now the refs dir). A role that sees `python-ref/ids.py:1-2` and passes it to Read gets a worktree-relative path that does not exist.\n\nQuestion: How should ork api output name a file read from the run refs dir?\nOptions:\n1. refs-relative: keep paths relative to ORK_REFS_DIR as built, and say so in the brief's Reference copies text\n2. absolute: print the absolute path for files under the refs dir so a role can pass it straight to Read\nRecommend: 2 - roles read refs only by absolute path, so absolute output is directly usable and cannot be mistaken for a worktree path\nDecision key: roles.api-refs-paths",
  "decision": "absolute: print the absolute path for files under the refs dir (adj recommendation 2)",
  "rationale": "Answered in ork on 2026-12-06: How should ork api output name a file read from the run refs dir?",
  "refs": [
    "S1111"
  ],
  "history": [
    {
      "date": "2026-12-06",
      "event": "ask"
    },
    {
      "date": "2026-12-06",
      "event": "decide"
    }
  ]
}
---
